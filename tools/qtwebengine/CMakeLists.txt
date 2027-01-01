cmake_minimum_required(VERSION 3.13)
project(viva_qtwebengine LANGUAGES CXX)

find_package(Qt5 5.11 REQUIRED COMPONENTS WebEngineWidgets WebChannel X11Extras)
find_package(PkgConfig REQUIRED)
pkg_check_modules(XCB REQUIRED IMPORTED_TARGET xcb)

add_library(viva-qtwebengine SHARED webview.cpp)
target_compile_features(viva-qtwebengine PRIVATE cxx_std_14)
target_link_libraries(viva-qtwebengine PRIVATE Qt5::WebEngineWidgets Qt5::WebChannel Qt5::X11Extras PkgConfig::XCB)
set_target_properties(viva-qtwebengine PROPERTIES AUTOMOC ON CXX_VISIBILITY_PRESET hidden)
