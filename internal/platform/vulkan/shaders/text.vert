#version 450

layout(push_constant) uniform TextFrame {
    vec2 viewport;
    vec2 origin;
    vec2 size;
    vec2 unused;
} frame;

layout(location = 0) in vec2 inPixel;
layout(location = 1) in vec2 inUV;
layout(location = 2) in vec4 inTint;

layout(location = 0) out vec2 outUV;
// outLocal is where the fragment falls in the label's own box, in logical
// pixels; the fragment cuts the picture's rounded corners with it.
layout(location = 1) out vec2 outLocal;
layout(location = 2) out vec4 outTint;

void main() {
    gl_Position = vec4(inPixel / frame.viewport * 2.0 - 1.0, 0.0, 1.0);
    outUV = inUV;
    outLocal = inPixel - frame.origin;
    outTint = inTint;
}
