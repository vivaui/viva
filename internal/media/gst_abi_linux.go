//go:build !viva_host && linux && (amd64 || arm64) && gstabi

package media

/*
#cgo pkg-config: gstreamer-1.0 gstreamer-app-1.0 gstreamer-video-1.0
#include <stddef.h>
#include <gst/gst.h>
#include <gst/app/gstappsink.h>
#include <gst/video/video.h>

static void viva_gst_abi_layout(size_t out[33]) {
	out[0] = sizeof(GValue);
	out[1] = offsetof(GValue, data);
	out[2] = sizeof(GError);
	out[3] = offsetof(GError, message);
	out[4] = sizeof(GstMapInfo);
	out[5] = offsetof(GstMapInfo, memory);
	out[6] = offsetof(GstMapInfo, flags);
	out[7] = offsetof(GstMapInfo, data);
	out[8] = offsetof(GstMapInfo, size);
	out[9] = offsetof(GstMapInfo, maxsize);
	out[10] = offsetof(GstMapInfo, user_data);
	out[11] = offsetof(GstMapInfo, _gst_reserved);
	out[12] = offsetof(GstVideoInfo, finfo);
	out[13] = offsetof(GstVideoInfo, flags);
	out[14] = offsetof(GstVideoInfo, width);
	out[15] = offsetof(GstVideoInfo, size);
	out[16] = offsetof(GstVideoInfo, offset);
	out[17] = offsetof(GstVideoInfo, stride);
	out[18] = offsetof(GstVideoMeta, meta);
	out[19] = offsetof(GstVideoMeta, buffer);
	out[20] = offsetof(GstVideoMeta, flags);
	out[21] = offsetof(GstVideoMeta, width);
	out[22] = offsetof(GstVideoMeta, n_planes);
	out[23] = offsetof(GstVideoMeta, offset);
	out[24] = offsetof(GstVideoMeta, stride);
	out[25] = sizeof(GstAppSinkCallbacks);
	out[26] = offsetof(GstAppSinkCallbacks, eos);
	out[27] = offsetof(GstAppSinkCallbacks, new_preroll);
	out[28] = offsetof(GstAppSinkCallbacks, new_sample);
	out[29] = offsetof(GstAppSinkCallbacks, new_event);
	out[30] = offsetof(GstAppSinkCallbacks, propose_allocation);
	out[31] = offsetof(GstAppSinkCallbacks, _gst_reserved);
	out[32] = offsetof(GstMessage, type);
}
*/
import "C"

import (
	"fmt"
	"unsafe"
)

func gstABILayoutMismatches() []string {
	var header [33]C.size_t
	C.viva_gst_abi_layout(&header[0])

	goLayout := [33]uintptr{
		unsafe.Sizeof(gstValue{}),
		unsafe.Offsetof(gstValue{}.data),
		unsafe.Sizeof(gstError{}),
		unsafe.Offsetof(gstError{}.message),
		unsafe.Sizeof(gstMapInfo{}),
		unsafe.Offsetof(gstMapInfo{}.memory),
		unsafe.Offsetof(gstMapInfo{}.flags),
		unsafe.Offsetof(gstMapInfo{}.data),
		unsafe.Offsetof(gstMapInfo{}.size),
		unsafe.Offsetof(gstMapInfo{}.maxsize),
		unsafe.Offsetof(gstMapInfo{}.user),
		unsafe.Offsetof(gstMapInfo{}.reserved),
		unsafe.Offsetof(gstVideoInfo{}.format),
		unsafe.Offsetof(gstVideoInfo{}.flags),
		unsafe.Offsetof(gstVideoInfo{}.width),
		unsafe.Offsetof(gstVideoInfo{}.size),
		unsafe.Offsetof(gstVideoInfo{}.offset),
		unsafe.Offsetof(gstVideoInfo{}.stride),
		unsafe.Offsetof(gstVideoMeta{}.flags),
		unsafe.Offsetof(gstVideoMeta{}.buffer),
		unsafe.Offsetof(gstVideoMeta{}.frameFlags),
		unsafe.Offsetof(gstVideoMeta{}.width),
		unsafe.Offsetof(gstVideoMeta{}.planes),
		unsafe.Offsetof(gstVideoMeta{}.offset),
		unsafe.Offsetof(gstVideoMeta{}.stride),
		unsafe.Sizeof(gstSinkCallbacks{}),
		unsafe.Offsetof(gstSinkCallbacks{}.eos),
		unsafe.Offsetof(gstSinkCallbacks{}.preroll),
		unsafe.Offsetof(gstSinkCallbacks{}.sample),
		unsafe.Offsetof(gstSinkCallbacks{}.newEvent),
		unsafe.Offsetof(gstSinkCallbacks{}.proposeAllocation),
		unsafe.Offsetof(gstSinkCallbacks{}.reserved),
		unsafe.Offsetof(gstMessage{}.kind),
	}
	names := [33]string{
		"sizeof(GValue)", "GValue.data", "sizeof(GError)", "GError.message",
		"sizeof(GstMapInfo)", "GstMapInfo.memory", "GstMapInfo.flags",
		"GstMapInfo.data", "GstMapInfo.size", "GstMapInfo.maxsize",
		"GstMapInfo.user_data", "GstMapInfo._gst_reserved",
		"GstVideoInfo.finfo", "GstVideoInfo.flags", "GstVideoInfo.width",
		"GstVideoInfo.size", "GstVideoInfo.offset", "GstVideoInfo.stride",
		"GstVideoMeta.meta", "GstVideoMeta.buffer", "GstVideoMeta.flags",
		"GstVideoMeta.width", "GstVideoMeta.n_planes", "GstVideoMeta.offset",
		"GstVideoMeta.stride", "sizeof(GstAppSinkCallbacks)",
		"GstAppSinkCallbacks.eos", "GstAppSinkCallbacks.new_preroll",
		"GstAppSinkCallbacks.new_sample", "GstAppSinkCallbacks.new_event",
		"GstAppSinkCallbacks.propose_allocation", "GstAppSinkCallbacks._gst_reserved",
		"GstMessage.type",
	}
	var mismatches []string
	for i, goValue := range goLayout {
		if got := uintptr(header[i]); got != goValue {
			mismatches = append(mismatches, fmt.Sprintf("%s: Go=%d C=%d", names[i], goValue, got))
		}
	}
	return mismatches
}
