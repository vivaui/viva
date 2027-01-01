#include <QAbstractEventDispatcher>
#include <QApplication>
#include <QFile>
#include <QPointer>
#include <QWebChannel>
#include <QWebEngineHistory>
#include <QWebEngineProfile>
#include <QWebEngineScript>
#include <QWebEngineScriptCollection>
#include <QWebEngineView>
#include <QWindow>
#include <QX11Info>
#include <xcb/xcb.h>

#include <cstdint>
#include <cstdlib>

namespace {
enum Event { Started, AddressChanged, Finished, Terminated, Message, FocusChanged, Navigate };
enum Action { Reload, Back, Forward, Focus, Blur };
enum State { Loading = 1, CanGoBack = 2, CanGoForward = 4 };
using Notify = int (*)(uintptr_t, int, int, const char *, const char *);

class Page final : public QWebEnginePage {
public:
    Page(QWebEngineProfile *profile, Notify notify, uintptr_t token)
        : QWebEnginePage(profile), notify_(notify), token_(token) {}

    int send(Event event, int detail, const QString &text = {}, const QString &title = {}) {
        return notify_ ? notify_(token_, event, detail, text.toUtf8().constData(), title.toUtf8().constData()) : 0;
    }

    void disconnectHost() { notify_ = nullptr; }

protected:
    bool acceptNavigationRequest(const QUrl &url, NavigationType type, bool mainFrame) override {
        int flags = (mainFrame ? 1 : 0) | (type == NavigationTypeLinkClicked || type == NavigationTypeFormSubmitted ? 2 : 0);
        return send(Navigate, flags, url.toString()) && notify_;
    }

    QWebEnginePage *createWindow(WebWindowType) override { return nullptr; }

private:
    Notify notify_;
    uintptr_t token_;
};

class MessageEndpoint final : public QObject {
    Q_OBJECT

public:
    explicit MessageEndpoint(Page *page) : QObject(page), page_(page) {}

public slots:
    void postMessage(const QString &text) { page_->send(Message, 0, text); }

private:
    Page *page_;
};

class View final : public QWebEngineView {
public:
    ~View() override {
        // Explicitly unbind the page before destroying it and its profile.
        blockSignals(true);
        setPage(nullptr);
        delete page;
        delete privateProfile;
        if (windowHandle() && windowHandle()->parent() == parentWindow) {
            windowHandle()->setParent(nullptr);
        }
        delete parentWindow;
    }

    QWindow *parentWindow = nullptr;
    QWebEngineProfile *privateProfile = nullptr;
    Page *page = nullptr;
    bool loading = false;
    QByteArray title;
};

bool ensureQt(const char *applicationName) {
    if (!QCoreApplication::instance()) {
        static int argc = 3;
        static char name[] = "viva";
        static char option[] = "-platform";
        static char xcb[] = "xcb";
        static char *argv[] = {name, option, xcb, nullptr};
        QApplication::setAttribute(Qt::AA_ShareOpenGLContexts);
        auto *app = new QApplication(argc, argv);
        app->setQuitOnLastWindowClosed(false);
        if (applicationName && *applicationName) {
            app->setApplicationName(QString::fromUtf8(applicationName));
        }
    }
    return qobject_cast<QApplication *>(QCoreApplication::instance()) &&
           QGuiApplication::platformName() == QStringLiteral("xcb");
}
} // namespace

extern "C" Q_DECL_EXPORT int viva_qt_webengine_abi() { return 3; }

extern "C" Q_DECL_EXPORT int viva_qt_webengine_init(const char *applicationName) {
    if (!ensureQt(applicationName)) {
        return 0;
    }
    auto *dispatcher = QAbstractEventDispatcher::instance();
    return dispatcher && dispatcher->inherits("QEventDispatcherGlib");
}

// Older Qt versions leave X11 events pending in a foreign main loop. Qt
// drives the same GLib context that GTK uses once the first Qt page is open.
extern "C" Q_DECL_EXPORT void viva_qt_webengine_run() { QApplication::exec(); }

extern "C" Q_DECL_EXPORT void viva_qt_webengine_quit() { QCoreApplication::quit(); }

extern "C" Q_DECL_EXPORT void *viva_qt_webengine_open(uintptr_t parent, Notify notify, uintptr_t token,
                                                      int ephemeral, int topFrameOnly) {
    auto *foreign = QWindow::fromWinId(WId(parent));
    if (!foreign) {
        return nullptr;
    }
    QFile channelScript(QStringLiteral(":/qtwebchannel/qwebchannel.js"));
    // Loading Qt WebChannel's resource is keyed to the library, not a file
    // from the app's working directory or user profile.
    auto *view = new View;
    view->parentWindow = foreign;
    if (ephemeral) {
        view->privateProfile = new QWebEngineProfile;
    }
    auto *profile = view->privateProfile ? view->privateProfile : QWebEngineProfile::defaultProfile();
    auto *page = new Page(profile, notify, token);
    view->page = page;
    view->setPage(page);
    auto *channel = new QWebChannel(page);
    channel->registerObject(QStringLiteral("vivaHost"), new MessageEndpoint(page));
    page->setWebChannel(channel);
    if (!channelScript.open(QIODevice::ReadOnly)) {
        delete view;
        return nullptr;
    }

    QWebEngineScript bridge;
    bridge.setInjectionPoint(QWebEngineScript::DocumentCreation);
    bridge.setWorldId(QWebEngineScript::MainWorld);
    bridge.setRunsOnSubFrames(!topFrameOnly);
    bridge.setSourceCode(QString::fromUtf8(channelScript.readAll()) + QStringLiteral(R"JS(
        (function () {
            if (window.viva || !window.qt || !window.qt.webChannelTransport) return;
            var host, pending = [];
            var viva = {
                onmessage: null,
                postMessage: function (text) {
                    text = String(text);
                    if (host) host.postMessage(text); else pending.push(text);
                },
                deliver: function (text) {
                    if (typeof viva.onmessage === 'function') viva.onmessage({ data: text });
                }
            };
            Object.defineProperty(window, 'viva', { value: viva });
            new QWebChannel(window.qt.webChannelTransport, function (channel) {
                host = channel.objects.vivaHost;
                pending.forEach(function (text) { host.postMessage(text); });
                pending = [];
            });
        })();
    )JS"));
    page->scripts().insert(bridge);
    QObject::connect(view, &QWebEngineView::loadStarted, view, [view, page] {
        view->loading = true;
        page->send(Started, 0, page->requestedUrl().toString(), page->title());
    });
    QObject::connect(view, &QWebEngineView::urlChanged, view, [page](const QUrl &url) {
        page->send(AddressChanged, 0, url.toString(), page->title());
    });
    QObject::connect(view, &QWebEngineView::loadFinished, view, [view, page](bool ok) {
        view->loading = false;
        page->send(Finished, ok, page->url().toString(), page->title());
    });
    QObject::connect(page, &QWebEnginePage::renderProcessTerminated, view,
                     [view, page](QWebEnginePage::RenderProcessTerminationStatus status, int) {
        view->loading = false;
        page->send(Terminated, status);
    });
    QObject::connect(qApp, &QApplication::focusChanged, view, [view, page](QWidget *old, QWidget *now) {
        const bool before = old && (old == view || view->isAncestorOf(old));
        const bool after = now && (now == view || view->isAncestorOf(now));
        if (before != after) {
            page->send(FocusChanged, after);
        }
    });

    view->winId();
    view->windowHandle()->setParent(foreign);
    return view;
}

extern "C" Q_DECL_EXPORT void viva_qt_webengine_place(View *view, int width, int height, double zoom, int shown) {
    if (shown) {
        view->setZoomFactor(zoom);
        view->resize(width, height);
        view->show();
    } else {
        view->hide();
    }
}

extern "C" Q_DECL_EXPORT void viva_qt_webengine_load(View *view, const char *text, const char *base, int html) {
    if (html) {
        view->setHtml(QString::fromUtf8(text), QUrl(QString::fromUtf8(base)));
    } else {
        view->load(QUrl(QString::fromUtf8(text)));
    }
}

extern "C" Q_DECL_EXPORT void viva_qt_webengine_eval(View *view, const char *script) {
    view->page->runJavaScript(QString::fromUtf8(script));
}

extern "C" Q_DECL_EXPORT int viva_qt_webengine_state(View *view) {
    return (view->loading ? Loading : 0) |
           (view->history()->canGoBack() ? CanGoBack : 0) |
           (view->history()->canGoForward() ? CanGoForward : 0);
}

extern "C" Q_DECL_EXPORT const char *viva_qt_webengine_title(View *view) {
    view->title = view->page->title().toUtf8();
    return view->title.constData();
}

extern "C" Q_DECL_EXPORT void viva_qt_webengine_action(View *view, int action) {
    switch (action) {
    case Reload: view->reload(); break;
    case Back: view->back(); break;
    case Forward: view->forward(); break;
    case Focus: view->windowHandle()->requestActivate(); view->setFocus(Qt::OtherFocusReason); break;
    case Blur: view->clearFocus(); break;
    }
}

extern "C" Q_DECL_EXPORT void viva_qt_webengine_close(View *view) {
    view->page->disconnectHost();
    view->hide();
    view->windowHandle()->setParent(nullptr);
    // GDK can destroy the old parent as soon as this call returns. Wait
    // until the X server has detached the child on Qt's connection.
    auto *connection = QX11Info::connection();
    auto barrier = xcb_get_input_focus(connection);
    std::free(xcb_get_input_focus_reply(connection, barrier, nullptr));
    view->deleteLater();
}

#include "webview.moc"
