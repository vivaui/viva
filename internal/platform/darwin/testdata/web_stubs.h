// Stub Go exports referenced by web_darwin.m so the native tests compile standalone.
void vivaWebMessage(uintptr_t handle, uint32_t id, char *utf8) { (void)handle; (void)id; (void)utf8; }
void vivaWebLoad(uintptr_t handle, uint32_t id, int phase, char *url, char *domain, int code, char *description) {
    (void)handle; (void)id; (void)phase; (void)url; (void)domain; (void)code; (void)description;
}
void vivaWebProcessTerminated(uintptr_t handle, uint32_t id) { (void)handle; (void)id; }
int vivaWebNavigate(uintptr_t handle, uint32_t id, char *url, int mainFrame, int userGesture) {
    (void)handle; (void)id; (void)url; (void)mainFrame; (void)userGesture; return 1;
}
int vivaWebNewWindow(uintptr_t handle, uint32_t id, char *url) { (void)handle; (void)id; (void)url; return 0; }
int vivaWebDownload(uintptr_t handle, uint32_t id, char *url) { (void)handle; (void)id; (void)url; return 0; }
char *vivaWebDownloadPath(uintptr_t handle, uint32_t id, uint64_t downloadID, char *folder, char *disposition, char *suggested, char *address) {
    (void)handle; (void)id; (void)downloadID; (void)folder; (void)disposition; (void)suggested; (void)address; return NULL;
}
void vivaWebDownloadDone(uint64_t downloadID, int succeeded) { (void)downloadID; (void)succeeded; }
void vivaWebCookies(uint64_t request, char *payload) { (void)request; (void)payload; }
int vivaWebServe(uintptr_t handle, uint32_t id, char *scheme, char *path, int *status,
                 char **headers, unsigned char **data, size_t *length) {
    (void)handle; (void)id; (void)scheme; (void)path; (void)status; (void)headers; (void)data; (void)length; return 0;
}
int vivaWebServeAsync(uintptr_t handle, uint32_t id, char *scheme, char *path, uint64_t request) {
    (void)handle; (void)id; (void)scheme; (void)path; (void)request; return 0;
}
void vivaWebReady(uintptr_t handle) { (void)handle; }
void viva_raise_watermark(void *host) { (void)host; }
