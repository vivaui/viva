#include <metal_stdlib>

using namespace metal;

struct RectangleInstance {
    float4 bounds;
    float4 color;
    float4 style;
    // A triangle's colors at its second and third corner; color is the first's.
    float4 shade1;
    float4 shade2;
};

struct VertexOutput {
    float4 position [[position]];
    float4 color;
    float2 localPosition;
    float2 size;
    float radius;
    float2 triA [[flat]];
    float2 triB [[flat]];
    float2 triC [[flat]];
    float2 coverageC [[flat]];
    float pixelSize [[flat]];
    uint triangleMask [[flat]];
};

// Low bits retain edgeMask+1; this bit is local to the rasterizer varyings.
constant uint boundedTriangleFlag = 1u << 8;
constant uint strokeQuadEdgeMask = 1u << 3;
constant uint coverageSourceFlag = 1u << 4;

static float cross2(float2 a, float2 b) { return a.x*b.y - a.y*b.x; }
static float segmentDistance(float2 p, float2 a, float2 b) {
    float2 edge = b - a;
    float along = saturate(dot(p - a, edge) / max(dot(edge, edge), 1e-12));
    return length(p - a - along * edge);
}
// Expand silhouette edges only; shared edges keep their supporting line.
static float2 fringeVertex(float2 previous, float2 position, float2 next, uint previousEdge, uint nextEdge, uint mask, float pixelSize) {
    float2 before = position - previous, after = next - position;
    float area = cross2(before, after);
    if (abs(area) < 1e-8 || mask == 0u) return position;
    float orientation = area > 0.0 ? 1.0 : -1.0;
    float h = 0.5 * pixelSize * orientation;
    float first = (mask & previousEdge) != 0u ? -h * length(before) : 0.0;
    float second = (mask & nextEdge) != 0u ? -h * length(after) : 0.0;
    return position + (first * after - second * before) / area;
}

vertex VertexOutput viva_rectangle_vertex(
    uint vertexID [[vertex_id]],
    uint instanceID [[instance_id]],
    const device RectangleInstance *instances [[buffer(0)]],
    constant float4 &viewportSize [[buffer(1)]]) {
    constexpr float2 corners[6] = {
        float2(0.0, 0.0),
        float2(1.0, 0.0),
        float2(0.0, 1.0),
        float2(0.0, 1.0),
        float2(1.0, 0.0),
        float2(1.0, 1.0),
    };

    RectangleInstance instance = instances[instanceID];
    bool isTriangle = instance.style.w > 0.5;
    float2 pixel;
    float2 localPixel;
    float2 size = instance.bounds.zw;
    float radius = instance.style.x;
    float2 triA = 0.0;
    float2 triB = 0.0;
    float2 triC = 0.0;
    float2 coverageC = 0.0;
    uint triangleMask = 0;
    float4 color = instance.color;
    if (isTriangle) {
        // Triangle slots: bounds=(p0, p1),
        // style=(p2.x, layer, p2.y, edgeMask+1), and the corner colors
        // color, shade1, shade2. The rasterizer interpolates them linearly
        // across the face, so a flat triangle (all three equal) is unchanged.
        // Isolated regular faces use one triangle; meshes and slivers use a quad.
        const float2 points[3] = {
            instance.bounds.xy,
            instance.bounds.zw,
            instance.style.xz,
        };
        uint edgeFlags = uint(instance.style.w + 0.5) - 1u;
        uint edgeMask = edgeFlags & 7u;
        bool hasCoverageSource = (edgeFlags & coverageSourceFlag) != 0u;
        float2 ab = points[1] - points[0], ac = points[2] - points[0];
        float2 bc = points[2] - points[1];
        float area = cross2(ab, ac);
        float longest2 = max(dot(ab, ab), max(dot(ac, ac), dot(bc, bc)));
        bool valid = all(isfinite(points[0])) && all(isfinite(points[1])) && all(isfinite(points[2])) &&
            isfinite(area) && isfinite(longest2) && abs(area) >= 1e-8;
        // A sliver's offset lines can meet thousands of pixels away. Rasterize
        // its finite support instead. Every face with a shared edge uses this
        // path: mixing hardware and analytic edge ownership cracks at fractional
        // scales because hardware snaps geometry to its own subpixel grid.
        // Above this aspect ratio the miter displacement is at most eight
        // device pixels. Below it the quad avoids both overflow and overdraw.
        bool bounded = valid && (hasCoverageSource || edgeMask != 7u || abs(area) < longest2 * 0.125);
        uint index = vertexID < 3 ? vertexID : 0u;
        uint previous = (index + 2u) % 3u;
        if (!valid) {
            pixel = 0.0;
        } else if (bounded) {
            float2 low = min(points[0], min(points[1], points[2])) - 0.5 * viewportSize.z;
            float2 high = max(points[0], max(points[1], points[2])) + 0.5 * viewportSize.z;
            pixel = mix(low, high, corners[vertexID]);
        } else {
            pixel = fringeVertex(points[previous], points[index], points[(index + 1u) % 3u], 1u << previous, 1u << index, edgeMask, viewportSize.z);
        }
        // Extrapolate corner colors so interpolation stays on the original mesh.
        if (valid && !hasCoverageSource) {
            float2 delta = pixel - points[0];
            color = instance.color + cross2(delta, ac) / area * (instance.shade1 - instance.color)
                + cross2(ab, delta) / area * (instance.shade2 - instance.color);
        }
        // A clipped flat stroke sends its antialiasing face in the shade slots.
        localPixel = hasCoverageSource ? instance.shade1.xy : float2(0.0);
        size = hasCoverageSource ? instance.shade1.zw : float2(0.0);
        coverageC = hasCoverageSource ? instance.shade2.xy : float2(0.0);
        radius = hasCoverageSource ? instance.shade2.z : 0.0;
        triA = points[0];
        triB = points[1];
        triC = points[2];
        triangleMask = (edgeFlags + 1u) | (bounded ? boundedTriangleFlag : 0u);
    } else if (instance.style.z > 0.0 || instance.shade1.w > 0.5) {
        // Shadow slots: bounds and style.x are the rounded rectangle that casts
        // the shadow, style.z its blur, shade1 = (offset.x, offset.y, spread, inset).
        // An outer quad grows by the most the shadow reaches; an inset shadow stays
        // strictly inside the casting rectangle. Offset, spread, blur and inset
        // travel to the fragment in triA, triB and triC, which a rectangle does not use.
        float inset = instance.shade1.w > 0.5 ? 1.0 : 0.0;
        float extent = inset > 0.5 ? 0.0 :
            instance.style.z + max(instance.shade1.z, 0.0) +
            max(max(instance.shade1.x, -instance.shade1.x), max(instance.shade1.y, -instance.shade1.y));
        pixel = instance.bounds.xy - extent + corners[vertexID] * (instance.bounds.zw + 2.0 * extent);
        localPixel = pixel - instance.bounds.xy;
        triA = instance.shade1.xy;
        triB = float2(instance.shade1.z, instance.style.z);
        triC = float2(inset, 0.0);
    } else {
        pixel = instance.bounds.xy + corners[vertexID] * instance.bounds.zw;
        localPixel = corners[vertexID] * instance.bounds.zw;
    }
    float2 normalized = float2(
        pixel.x / viewportSize.x * 2.0 - 1.0,
        1.0 - pixel.y / viewportSize.y * 2.0
    );

    VertexOutput output;
    output.position = float4(normalized, 0.0, 1.0);
    output.color = color;
    output.localPosition = localPixel;
    output.size = size;
    output.radius = radius;
    output.triA = triA;
    output.triB = triB;
    output.triC = triC;
    output.coverageC = coverageC;
    output.pixelSize = viewportSize.z;
    output.triangleMask = triangleMask;
    return output;
}

// Signed pixel distance from p to the directed line a→b.
static float edgeDistance(float2 p, float2 a, float2 b) {
    float2 edge = b - a;
    float length = max(sqrt(edge.x * edge.x + edge.y * edge.y), 1e-6);
    return (edge.x * (p.y - a.y) - edge.y * (p.x - a.x)) / length;
}

// Logical pixels per device pixel at this fragment. Coordinates here are
// logical, so an edge feathered over a fixed logical band is that many device
// pixels wide on a scaled display: 1.5 logical pixels is a 3-pixel smear at 2x.
// Antialiasing one device pixel wide keeps thin strokes and corners crisp at
// any scale.
static float devicePixel(float2 position) {
    return max(fwidth(position).x, 1e-4);
}

// Signed distance from p to a rounded box centred on the origin.
static float roundedBoxDistance(float2 p, float2 halfSize, float radius) {
    float2 q = abs(p) - halfSize + radius;
    return length(max(q, 0.0)) + min(max(q.x, q.y), 0.0) - radius;
}

// A soft shadow. The shadow's shape is the casting rectangle moved by the
// offset and grown by the spread (the corner radius grows with it, a sharp
// corner staying sharp). Its edge is spread over a band of blur on either side:
// a smoothstep of the signed distance, which follows a Gaussian of deviation
// blur / 2 (the CSS box-shadow blur) to within a few percent. The casting
// rectangle itself is cut out, so a translucent surface drawn over the shadow is
// not darkened by it.
static float4 shadowColor(VertexOutput input, float pixel) {
    float2 offset = input.triA;
    float spread = input.triB.x;
    float blur = input.triB.y;
    bool inset = input.triC.x > 0.5;
    float hole = min(input.radius, min(input.size.x, input.size.y) * 0.5);
    float inside = roundedBoxDistance(input.localPosition - input.size * 0.5, input.size * 0.5, hole);
    if (inset) {
        float2 rawHalf = input.size * 0.5 - spread;
        float alpha = 1.0;
        if (rawHalf.x > 0.0 && rawHalf.y > 0.0) {
            float radius = input.radius > 0.0 ? clamp(input.radius - spread, 0.0, min(rawHalf.x, rawHalf.y)) : 0.0;
            float distance = roundedBoxDistance(input.localPosition - input.size * 0.5 - offset, rawHalf, radius);
            float t = saturate(0.5 + distance / max(2.0 * blur, pixel));
            alpha = t * t * (3.0 - 2.0 * t);
        }
        alpha *= saturate(0.5 - inside / pixel);
        return float4(input.color.rgb, input.color.a * alpha);
    }
    float2 halfSize = max(input.size * 0.5 + spread, 0.0);
    float radius = input.radius > 0.0 ? clamp(input.radius + spread, 0.0, min(halfSize.x, halfSize.y)) : 0.0;
    float distance = roundedBoxDistance(input.localPosition - input.size * 0.5 - offset, halfSize, radius);
    float t = saturate(0.5 - distance / (2.0 * blur));
    float alpha = t * t * (3.0 - 2.0 * t);
    alpha *= 1.0 - saturate(0.5 - inside / pixel);
    return float4(input.color.rgb, input.color.a * alpha);
}

fragment float4 viva_rectangle_fragment(VertexOutput input [[stage_in]]) {
    float shapePixel = devicePixel(input.localPosition);
    if (input.triangleMask > 0) {
        // Winding-independent coverage: the signed distance to the nearest
        // outer mesh edge is feathered over one device pixel, the same band
        // the rounded-rect corners use. Shared tessellation edges stay opaque.
        float area2 = (input.triB.x - input.triA.x) * (input.triC.y - input.triA.y) -
            (input.triB.y - input.triA.y) * (input.triC.x - input.triA.x);
        float sign = area2 > 0.0 ? 1.0 : -1.0;
        uint edgeFlags = (input.triangleMask & ~boundedTriangleFlag) - 1u;
        uint edgeMask = edgeFlags & 7u;
        // Use the actual sample position, not interpolation over an acute face.
        float2 p = input.position.xy * input.pixelSize;
        float pixel = input.pixelSize;
        float2 low = min(input.triA, min(input.triB, input.triC)) - 0.5 * pixel;
        float2 high = max(input.triA, max(input.triB, input.triC)) + 0.5 * pixel;
        if (any(p < low) || any(p > high)) {
            return 0.0;
        }
        if ((input.triangleMask & boundedTriangleFlag) != 0u) {
            const float2 points[3] = {input.triA, input.triB, input.triC};
            for (uint i = 0; i < 3; i++) {
                if ((edgeMask & (1u << i)) != 0u) {
                    continue;
                }
                // Evaluate in device coordinates: dividing a sample by 3 first
                // can turn an exactly shared sample into a gap at 3x scale.
                float2 a = points[i] / pixel, b = points[(i + 1u) % 3u] / pixel;
                float direction = sign;
                // Both faces evaluate the same ordered endpoints, so rounding
                // cannot put a sample on the outside (or inside) of both.
                if (a.x > b.x || (a.x == b.x && a.y > b.y)) {
                    float2 swap = a;
                    a = b;
                    b = swap;
                    direction = -direction;
                }
                float2 edge = b - a;
                float side = direction * cross2(edge, input.position.xy - a);
                edge *= direction;
                // Screen-space top-left rule: a shared edge belongs to one face.
                bool topLeft = edge.y < 0.0 || (edge.y == 0.0 && edge.x > 0.0);
                if (side < 0.0 || (side == 0.0 && !topLeft)) {
                    return 0.0;
                }
            }
        }
        // The clipped face owns the sample. Its original outline determines
        // the feathering, even when clipping removed every silhouette edge.
        float2 coverageA = input.triA, coverageB = input.triB, coverageC = input.triC;
        uint coverageFlags = edgeFlags;
        float coverageSign = sign;
        if ((edgeFlags & coverageSourceFlag) != 0u) {
            coverageA = input.localPosition;
            coverageB = input.size;
            coverageC = input.coverageC;
            coverageFlags = uint(input.radius + 0.5);
            coverageSign = cross2(coverageB - coverageA, coverageC - coverageA) > 0.0 ? 1.0 : -1.0;
        }
        uint coverageMask = coverageFlags & 7u;
        float d0 = (coverageMask & 1u) != 0u ? coverageSign * edgeDistance(p, coverageA, coverageB) : 1e6;
        float d1 = (coverageMask & 2u) != 0u ? coverageSign * edgeDistance(p, coverageB, coverageC) : 1e6;
        float d2 = (coverageMask & 4u) != 0u ? coverageSign * edgeDistance(p, coverageC, coverageA) : 1e6;
        float inside = min(d0, min(d1, d2));
        bool strokeQuad = (coverageFlags & strokeQuadEdgeMask) != 0u;
        float2 oppositeStart, oppositeEnd;
        if (strokeQuad) {
            // The shared diagonal decides ownership, but coverage depends on both long edges.
            bool firstHalf = (coverageMask & 1u) != 0u;
            float2 from = firstHalf ? coverageA : coverageC;
            float2 to = firstHalf ? coverageB : coverageA;
            oppositeStart = firstHalf ? coverageC : coverageB;
            oppositeEnd = oppositeStart + (to - from);
            float primary = firstHalf ? d0 : d2;
            inside = min(inside, coverageSign * edgeDistance(oppositeStart, from, to) - primary);
        }
        if (inside < 0.0) {
            // Use the visible edge segments for the outward fringe. A clipped
            // stroke's original edges may extend beyond the cut.
            bool clippedStroke = (edgeFlags & coverageSourceFlag) != 0u;
            uint fringeMask = clippedStroke ? edgeMask : coverageMask;
            float s0 = (fringeMask & 1u) != 0u ? segmentDistance(p, input.triA, input.triB) : 1e6;
            float s1 = (fringeMask & 2u) != 0u ? segmentDistance(p, input.triB, input.triC) : 1e6;
            float s2 = (fringeMask & 4u) != 0u ? segmentDistance(p, input.triC, input.triA) : 1e6;
            float opposite = strokeQuad && !clippedStroke ? segmentDistance(p, oppositeStart, oppositeEnd) : 1e6;
            inside = -min(min(s0, s1), min(s2, opposite));
        }
        float coverage = coverageMask == 0 ? 1.0 : saturate(0.5 + inside / pixel);
        float4 shade = saturate(input.color);
        return float4(shade.rgb, shade.a * coverage);
    }
    if (input.triB.y > 0.0 || input.triC.x > 0.5) {
        return shadowColor(input, shapePixel);
    }
    float radius = min(input.radius, min(input.size.x, input.size.y) * 0.5);
    if (radius <= 0.0) {
        return input.color;
    }
    float2 centered = input.localPosition - input.size * 0.5;
    float2 inner = input.size * 0.5 - radius;
    float2 distanceVector = abs(centered) - inner;
    float distance = length(max(distanceVector, 0.0)) + min(max(distanceVector.x, distanceVector.y), 0.0) - radius;
    float coverage = saturate(0.5 - distance / shapePixel);
    return float4(input.color.rgb, input.color.a * coverage);
}

struct TextVertexOutput {
    float4 position [[position]];
    float2 textureCoordinate;
    // The colour at this corner, multiplied into the picture there: a plain
    // label is opaque white, a warped one shades or fades as the caller asked.
    float4 tint;
    // Where this corner falls in the label's own box, the box's size, and the
    // radius an image label rounds its corners by: zero radius keeps the label a
    // plain quad, warped labels stay square.
    float2 local;
    float2 size;
    float radius;
};

// Per-label draw values: where the label's box starts, its size, and the radius
// its picture's corners are cut by (zero for text and for warped labels).
struct TextLabelUniform {
    float2 origin;
    float2 size;
    float radius;
};

struct TextVertex {
    float2 pixel;
    float2 textureCoordinate;
    float4 tint;
};

// viva_text_vertex draws the label's tessellated picture. Source tiles are
// clipped from the original triangles, keeping their positions, UVs and tints.
vertex TextVertexOutput viva_text_vertex(
    uint vertexID [[vertex_id]],
    constant TextVertex *vertices [[buffer(2)]],
    constant TextLabelUniform &label [[buffer(3)]],
    constant float2 &viewportSize [[buffer(1)]]) {
    TextVertex selected = vertices[vertexID];
    float2 normalized = float2(
        selected.pixel.x / viewportSize.x * 2.0 - 1.0,
        1.0 - selected.pixel.y / viewportSize.y * 2.0
    );

    TextVertexOutput output;
    output.position = float4(normalized, 0.0, 1.0);
    output.textureCoordinate = selected.textureCoordinate;
    output.tint = selected.tint;
    output.local = selected.pixel - label.origin;
    output.size = label.size;
    output.radius = label.radius;
    return output;
}

fragment float4 viva_text_fragment(
    TextVertexOutput input [[stage_in]],
    texture2d<float> texture [[texture(0)]]) {
    constexpr sampler textureSampler(
        mag_filter::linear,
        min_filter::linear,
        address::clamp_to_edge
    );
    // Both the picture and the tint are premultiplied, so a tint scales all four
    // channels: that keeps edges and glyph coverage correct as a label fades.
    float4 tint = float4(input.tint.rgb * input.tint.a, input.tint.a);
    float4 sample = texture.sample(textureSampler, input.textureCoordinate) * tint;
    float radius = min(input.radius, min(input.size.x, input.size.y) * 0.5);
    if (radius <= 0.0) {
        return sample;
    }
    // The same rounded-box distance the rectangle fragment uses, in the label's
    // own logical pixels: the picture's corners are cut and feathered over one
    // device pixel.
    float2 centered = input.local - input.size * 0.5;
    float2 inner = input.size * 0.5 - radius;
    float2 distanceVector = abs(centered) - inner;
    float distance = length(max(distanceVector, 0.0)) + min(max(distanceVector.x, distanceVector.y), 0.0) - radius;
    float coverage = saturate(0.5 - distance / devicePixel(input.local));
    return sample * coverage;
}
