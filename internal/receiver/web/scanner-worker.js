"use strict";

function cross(a, b, c) {
  return (b.x - a.x) * (c.y - a.y) - (b.y - a.y) * (c.x - a.x);
}

function polygonArea(points) {
  let sum = 0;
  for (let i = 0; i < points.length; i++) {
    const a = points[i], b = points[(i + 1) % points.length];
    sum += a.x * b.y - a.y * b.x;
  }
  return Math.abs(sum) / 2;
}

function convexHull(points) {
  points.sort((a, b) => a.x - b.x || a.y - b.y);
  function side(ordered) {
    const hull = [];
    for (const point of ordered) {
      while (hull.length > 1 && cross(hull[hull.length - 2], hull[hull.length - 1], point) <= 0) hull.pop();
      hull.push(point);
    }
    hull.pop();
    return hull;
  }
  return side(points).concat(side(points.reverse()));
}

function fourCorners(hull) {
  if (hull.length < 4) return null;
  const corners = hull.slice();
  while (corners.length > 4) {
    let smallest = Infinity, remove = 0;
    for (let i = 0; i < corners.length; i++) {
      const a = corners[(i + corners.length - 1) % corners.length];
      const b = corners[i], c = corners[(i + 1) % corners.length];
      const area = Math.abs(cross(a, b, c));
      if (area < smallest) { smallest = area; remove = i; }
    }
    corners.splice(remove, 1);
  }
  if (polygonArea(corners) < polygonArea(hull) * 0.80) return null;
  let start = 0;
  for (let i = 1; i < 4; i++) {
    if (corners[i].x + corners[i].y < corners[start].x + corners[start].y) start = i;
  }
  return corners.slice(start).concat(corners.slice(0, start));
}

function contrastThreshold(gray) {
  const counts = new Uint32Array(256);
  let total = 0;
  for (const value of gray) {
    counts[value]++;
    total += value;
  }
  let lowCount = 0, lowSum = 0, best = 0, threshold = 127;
  for (let i = 0; i < 255; i++) {
    lowCount += counts[i];
    lowSum += i * counts[i];
    const highCount = gray.length - lowCount;
    if (!lowCount || !highCount) continue;
    const gap = lowSum / lowCount - (total - lowSum) / highCount;
    const score = lowCount * highCount * gap * gap;
    if (score > best) { best = score; threshold = i; }
  }
  return threshold;
}

function edgeCoverage(a, b, gradient, width, height) {
  const dx = b.x - a.x, dy = b.y - a.y;
  const length = Math.hypot(dx, dy);
  let edge = 0;
  const samples = 24;
  for (let i = 1; i < samples; i++) {
    const x = a.x + dx * i / samples, y = a.y + dy * i / samples;
    let supported = false;
    for (let delta = -4; delta <= 4; delta++) {
      const xx = Math.round(x - dy * delta / length), yy = Math.round(y + dx * delta / length);
      if (xx >= 0 && xx < width && yy >= 0 && yy < height && gradient[yy * width + xx] >= 40) {
        supported = true;
        break;
      }
    }
    if (supported) edge++;
  }
  return edge / (samples - 1);
}

// Extract the convex outline of each sufficiently large component. Row extrema
// give the same hull as all component pixels and keep the sort small.
function componentOutlines(mask, width, height, visit) {
  const queued = new Uint32Array(mask.length);
  for (let i = 0; i < mask.length; i++) {
    if (!mask[i]) continue;
    let count = 1, minX = width, maxX = 0, minY = height, maxY = 0;
    queued[0] = i;
    mask[i] = 0;
    for (let n = 0; n < count; n++) {
      const pixel = queued[n], x = pixel % width, y = Math.floor(pixel / width);
      minX = Math.min(minX, x);
      maxX = Math.max(maxX, x);
      minY = Math.min(minY, y);
      maxY = Math.max(maxY, y);
      for (let yy = Math.max(0, y - 1); yy <= Math.min(height - 1, y + 1); yy++) {
        for (let xx = Math.max(0, x - 1); xx <= Math.min(width - 1, x + 1); xx++) {
          const neighbor = yy * width + xx;
          if (mask[neighbor]) {
            mask[neighbor] = 0;
            queued[count++] = neighbor;
          }
        }
      }
    }
    const touchedSides = Number(minX < 2) + Number(maxX >= width - 2) + Number(minY < 2) + Number(maxY >= height - 2);
    if (touchedSides >= 3 || (maxX - minX) * (maxY - minY) < width * height * 0.18) continue;
    const left = new Int32Array(height).fill(width);
    const right = new Int32Array(height).fill(-1);
    for (let n = 0; n < count; n++) {
      const pixel = queued[n], x = pixel % width, y = Math.floor(pixel / width);
      left[y] = Math.min(left[y], x);
      right[y] = Math.max(right[y], x);
    }
    const points = [];
    for (let y = minY; y <= maxY; y++) {
      if (right[y] < 0) continue;
      points.push({ x: left[y], y });
      if (right[y] !== left[y]) points.push({ x: right[y], y });
    }
    visit(convexHull(points));
  }
}

// Vote for long lines using the gradient perpendicular to each candidate side.
// This can recover a paper edge even when shadows or the edge of the photo
// prevent the four sides from forming a single connected outline.
function paperLines(along, across, width, height, vertical) {
  const span = vertical ? height : width, extent = vertical ? width : height;
  const middle = (span - 1) / 2, margin = Math.ceil(span * 0.24);
  const binSize = 2, binCount = Math.ceil((extent + 2 * margin) / binSize);
  const positions = Array.from({ length: 41 }, (_, index) => (index - 20) / 50);
  const votes = positions.map(() => new Uint32Array(binCount));
  const indexAt = vertical ? (t, u) => t * width + u : (t, u) => u * width + t;
  const stride = vertical ? 1 : width;
  for (let t = 2; t < span - 2; t += 2) {
    for (let u = 2; u < extent - 2; u++) {
      const index = indexAt(t, u), magnitude = Math.abs(along[index]);
      if (magnitude < 14 || Math.abs(across[index]) > magnitude * 0.85 ||
          magnitude < Math.abs(along[index - stride]) || magnitude <= Math.abs(along[index + stride])) continue;
      const direction = -across[index] / along[index];
      const weight = 12 + Math.min(magnitude, 80);
      for (let s = 0; s < positions.length; s++) {
        const slope = positions[s];
        if (Math.abs(slope - direction) > 0.30) continue;
        const bin = Math.round((u - slope * (t - middle) + margin) / binSize);
        votes[s][bin] += weight;
      }
    }
  }

  const peaks = [];
  for (const [index, bins] of votes.entries()) {
    for (let bin = 1; bin < binCount - 1; bin++) {
      if (bins[bin] < span * 1.5 || bins[bin] < bins[bin - 1] || bins[bin] <= bins[bin + 1]) continue;
      peaks.push({ offset: bin * binSize - margin, slope: positions[index], votes: bins[bin] });
    }
  }
  peaks.sort((a, b) => b.votes - a.votes);

  const lines = [];
  for (const peak of peaks) {
    if (lines.some((line) => Math.abs(line.offset - peak.offset) < 9 && Math.abs(line.slope - peak.slope) < 0.10)) continue;
    let count = 0, sumT = 0, sumU = 0, sumTT = 0, sumTU = 0;
    let start = span, end = 0;
    for (let t = 2; t < span - 2; t += 2) {
      const x = t - middle;
      const center = Math.round(peak.offset + peak.slope * x);
      let best = 14, edgePosition = 0;
      for (let u = Math.max(1, center - 3); u <= Math.min(extent - 2, center + 3); u++) {
        const index = indexAt(t, u), normal = along[index];
        const strength = Math.abs(normal) - Math.abs(across[index] + peak.slope * normal);
        if (strength > best) { best = strength; edgePosition = u; }
      }
      if (!edgePosition) continue;
      count++;
      sumT += x;
      sumU += edgePosition;
      sumTT += x * x;
      sumTU += x * edgePosition;
      start = Math.min(start, t);
      end = t;
    }
    if (count < span * 0.13 || end - start < span * 0.32) continue;
    const slope = (sumTU - sumT * sumU / count) / (sumTT - sumT * sumT / count);
    const offset = (sumU - slope * sumT) / count;
    lines.push({ slope, offset, intercept: offset - slope * middle });
    if (lines.length >= 10) break;
  }
  return lines;
}

function intersectPaperLines(vertical, horizontal) {
  const x = (vertical.intercept + vertical.slope * horizontal.intercept) /
    (1 - vertical.slope * horizontal.slope);
  return { x, y: horizontal.intercept + horizontal.slope * x };
}

function directionalSupport(a, b, gx, gy, width, height) {
  const length = Math.hypot(b.x - a.x, b.y - a.y);
  const nx = (a.y - b.y) / length, ny = (b.x - a.x) / length;
  let positive = 0, negative = 0, visible = 0;
  for (let step = 1; step < 24; step++) {
    const x = a.x + (b.x - a.x) * step / 24, y = a.y + (b.y - a.y) * step / 24;
    if (x < 0 || x >= width || y < 0 || y >= height) continue;
    visible++;
    let response = 0;
    for (let shift = -3; shift <= 3; shift++) {
      const xx = Math.round(x + nx * shift), yy = Math.round(y + ny * shift);
      if (xx < 1 || xx >= width - 1 || yy < 1 || yy >= height - 1) continue;
      const index = yy * width + xx;
      const normal = nx * gx[index] + ny * gy[index], tangent = ny * gx[index] - nx * gy[index];
      if (Math.abs(normal) > Math.max(Math.abs(response), Math.abs(tangent))) response = normal;
    }
    if (response >= 17) positive++;
    if (response <= -17) negative++;
  }
  return visible >= 11 ? Math.max(positive, negative) / visible : 0;
}

function findOpenOutline(gx, gy, width, height) {
  const vertical = paperLines(gx, gy, width, height, true);
  const horizontal = paperLines(gy, gx, width, height, false);
  const boundary = (position) => ({ slope: 0, intercept: position, offset: position, inferred: true });
  const pairs = (lines, extent) => {
    const ordered = [...lines, boundary(0), boundary(extent - 1)].sort((a, b) => a.offset - b.offset);
    return ordered.flatMap((line, index) => ordered.slice(index + 1)
      .filter((other) => other.offset - line.offset >= extent * 0.32 && !(line.inferred && other.inferred))
      .map((other) => [line, other]));
  };
  let best = null, bestScore = 0;
  const widthPairs = pairs(vertical, width), heightPairs = pairs(horizontal, height);
  for (const [left, right] of widthPairs) {
    for (const [top, bottom] of heightPairs) {
      const sides = [top, right, bottom, left];
      const inferred = sides.filter((line) => line.inferred).length;
      if (inferred > 1) continue;
      const corners = [intersectPaperLines(left, top), intersectPaperLines(right, top),
        intersectPaperLines(right, bottom), intersectPaperLines(left, bottom)];
      const area = polygonArea(corners);
      if (area < width * height * (inferred ? 0.32 : 0.18) || corners.some((corner, i) =>
        corner.x < -width * 0.12 || corner.x > width * 1.12 || corner.y < -height * 0.12 || corner.y > height * 1.12 ||
        cross(corner, corners[(i + 1) % 4], corners[(i + 2) % 4]) < area * 0.16)) continue;
      let coverage = 0, sideCount = 0;
      for (const [i, start] of corners.entries()) {
        if (sides[i].inferred) continue;
        const support = directionalSupport(start, corners[(i + 1) % 4], gx, gy, width, height);
        if (support < 0.50) break;
        coverage += support;
        sideCount++;
      }
      if (sideCount + inferred !== 4) continue;
      const score = Math.sqrt(area) * coverage / sideCount * (inferred ? 0.85 : 1);
      if (score > bestScore) {
        best = { corners, clipped: Boolean(inferred) };
        bestScore = score;
      }
    }
  }
  return best;
}

function luminance(data, pixel) {
  return (77 * data[pixel] + 150 * data[pixel + 1] + 29 * data[pixel + 2]) >> 8;
}

function detectScanCorners({ data, width, height }) {
  const gray = new Uint8Array(width * height);
  const gradient = new Uint16Array(gray.length);
  const gradientsX = new Int16Array(gray.length), gradientsY = new Int16Array(gray.length);
  for (let i = 0; i < gray.length; i++) gray[i] = luminance(data, 4 * i);
  const edges = new Uint8Array(gray.length);
  for (let y = 1; y < height - 1; y++) {
    for (let x = 1; x < width - 1; x++) {
      const i = y * width + x;
      const gx = (gray[i + 1] - gray[i - 1]) * 2 +
        gray[i - width + 1] - gray[i - width - 1] + gray[i + width + 1] - gray[i + width - 1];
      const gy = (gray[i + width] - gray[i - width]) * 2 +
        gray[i + width - 1] - gray[i - width - 1] + gray[i + width + 1] - gray[i - width + 1];
      const strength = Math.abs(gx) + Math.abs(gy);
      gradient[i] = strength;
      gradientsX[i] = gx;
      gradientsY[i] = gy;
      if (strength >= 64) {
        edges.fill(1, i - width - 1, i - width + 2);
        edges.fill(1, i - 1, i + 2);
        edges.fill(1, i + width - 1, i + width + 2);
      }
    }
  }
  let best = null, bestScore = 0;
  function consider(hull) {
    const corners = fourCorners(hull);
    if (!corners) return;
    const area = polygonArea(corners);
    if (area < width * height * 0.18) return;
    let support = 0;
    for (let i = 0; i < 4; i++) {
      const a = corners[i], b = corners[(i + 1) % 4], c = corners[(i + 2) % 4];
      const edge = Math.hypot(b.x - a.x, b.y - a.y);
      const nextEdge = Math.hypot(c.x - b.x, c.y - b.y);
      if (edge < Math.min(width, height) * 0.15 || cross(a, b, c) < edge * nextEdge * 0.24) return;
      const coverage = edgeCoverage(a, b, gradient, width, height);
      if (coverage < 0.37) return;
      support += coverage;
    }
    const score = area * (0.3 + 0.7 * support / 4);
    if (score > bestScore) {
      best = corners;
      bestScore = score;
    }
  }
  componentOutlines(edges, width, height, consider);
  const threshold = contrastThreshold(gray);
  for (const light of [true, false]) {
    const region = new Uint8Array(gray.length);
    for (let i = 0; i < gray.length; i++) region[i] = Number((gray[i] > threshold) === light);
    componentOutlines(region, width, height, consider);
  }
  const frame = best ? { corners: best, clipped: false } : findOpenOutline(gradientsX, gradientsY, width, height);
  if (!frame) return null;
  const corners = frame.corners.map(({ x, y }) => ({ x: x / (width - 1), y: y / (height - 1) }));
  const clipped = frame.clipped || corners.some(({ x, y }) => x < 0 || x > 1 || y < 0 || y > 1);
  return { corners, clipped };
}

function transformScanPage({ data, width, height }, corners, rotation = 0, paddingAlpha = 255) {
  if (corners?.length !== 4 || corners.some(({ x, y }) => !Number.isFinite(x) || !Number.isFinite(y) ||
      x < -0.13 || x > 1.13 || y < -0.13 || y > 1.13) ||
      corners.some((p, i) => cross(p, corners[(i + 1) % 4], corners[(i + 2) % 4]) < 0.0001)) {
    throw new Error("scanInvalidCorners");
  }
  let points = corners.map(({ x, y }) => ({ x: x * (width - 1), y: y * (height - 1) }));
  const shift = (4 - rotation % 4) % 4;
  if (shift) points = points.slice(shift).concat(points.slice(0, shift));
  const [a, b, c, d] = points;
  const length = (u, v) => Math.hypot(v.x - u.x, v.y - u.y);
  const rawWidth = Math.max(length(a, b), length(d, c));
  const rawHeight = Math.max(length(a, d), length(b, c));
  const scale = Math.min(1, Math.max(width, height) / Math.max(rawWidth, rawHeight));
  const cols = Math.max(2, Math.round(rawWidth * scale) + 1);
  const rows = Math.max(2, Math.round(rawHeight * scale) + 1);
  // Map the output rectangle back to the four corners of the source photo.
  const dx1 = b.x - c.x, dx2 = d.x - c.x, dy1 = b.y - c.y, dy2 = d.y - c.y;
  const sx = a.x - b.x + c.x - d.x, sy = a.y - b.y + c.y - d.y;
  const determinant = dx1 * dy2 - dx2 * dy1;
  if (Math.abs(determinant) < 0.01) throw new Error("scanInvalidCorners");
  const g = (sx * dy2 - dx2 * sy) / determinant, h = (dx1 * sy - sx * dy1) / determinant;
  const ax = b.x - a.x + g * b.x, bx = d.x - a.x + h * d.x;
  const ay = b.y - a.y + g * b.y, by = d.y - a.y + h * d.y;
  const pixels = new Uint8ClampedArray(cols * rows * 4);
  for (let y = 0; y < rows; y++) {
    const v = y / (rows - 1);
    for (let x = 0; x < cols; x++) {
      const u = x / (cols - 1);
      const divisor = 1 + g * u + h * v;
      const px = (a.x + ax * u + bx * v) / divisor;
      const py = (a.y + ay * u + by * v) / divisor;
      const dest = 4 * (y * cols + x);
      if (px < -0.01 || px > width - 0.99 || py < -0.01 || py > height - 0.99) {
        pixels.fill(255, dest, dest + 4);
        pixels[dest + 3] = paddingAlpha;
        continue;
      }
      const clampedX = Math.max(0, Math.min(width - 1, px));
      const clampedY = Math.max(0, Math.min(height - 1, py));
      const fx = Math.floor(clampedX), fy = Math.floor(clampedY);
      const dx = clampedX - fx, dy = clampedY - fy;
      const p = 4 * (fy * width + fx), right = fx + 1 < width ? 4 : 0;
      const below = fy + 1 < height ? 4 * width : 0;
      for (let channel = 0; channel < 3; channel++) {
        const i = p + channel;
        pixels[dest + channel] = (1 - dy) * ((1 - dx) * data[i] + dx * data[i + right]) +
          dy * ((1 - dx) * data[i + below] + dx * data[i + right + below]);
      }
      pixels[dest + 3] = 255;
    }
  }
  return { data: pixels, width: cols, height: rows };
}

function paperGridExtrema(grid, columns, rows, radius, combine) {
  const across = new Uint8Array(grid.length);
  const result = new Uint8Array(grid.length);
  for (let y = 0; y < rows; y++) {
    const start = y * columns;
    for (let x = 0; x < columns; x++) {
      let value = grid[start + x];
      for (let i = Math.max(0, x - radius); i <= Math.min(columns - 1, x + radius); i++) {
        value = combine(value, grid[start + i]);
      }
      across[start + x] = value;
    }
  }
  for (let y = 0; y < rows; y++) {
    for (let x = 0; x < columns; x++) {
      let value = across[y * columns + x];
      for (let i = Math.max(0, y - radius); i <= Math.min(rows - 1, y + radius); i++) {
        value = combine(value, across[i * columns + x]);
      }
      result[y * columns + x] = value;
    }
  }
  return result;
}

function scanRimProfile(data, side, limit) {
  const { length, start, along, inward } = side;
  const profile = new Uint8Array(length);
  for (let offset = 0; offset < length; offset++) {
    const outer = start + along * offset;
    if (!data[4 * outer + 3]) continue;

    // Sample inside the neighboring paper, including at a rounded corner
    // where both sides of the crop can contain the dark surroundings.
    const near = Math.max(limit + 2, Math.min(length - limit - 3, offset));
    const inner = start + along * near + inward * (limit + 3);
    const a = 4 * inner, b = 4 * (inner + inward * 4), c = 4 * (inner + inward * 9);
    if (!data[a + 3] || !data[b + 3] || !data[c + 3]) continue;
    const first = luminance(data, a), second = luminance(data, b), third = luminance(data, c);
    const paper = first + second + third - Math.min(first, second, third) - Math.max(first, second, third);
    if (paper < 132 || luminance(data, 4 * outer) > paper - Math.max(26, paper * 0.22)) continue;

    const paperEdge = paper - Math.max(12, paper * 0.10);
    let depth = 1;
    for (; depth <= limit; depth++) {
      const pixel = 4 * (outer + depth * inward);
      if (!data[pixel + 3] || luminance(data, pixel) >= paperEdge) break;
    }
    profile[offset] = depth;
  }
  return profile;
}

function scanRimFill(profile, limit) {
  const length = profile.length;
  const gap = Math.max(2, Math.round(length / 320));
  const thinned = paperGridExtrema(profile, length, 1, gap, Math.min);
  const smooth = paperGridExtrema(thinned, length, 1, gap, Math.max);
  const fill = new Uint8Array(length);
  const corner = Math.max(3, Math.round(limit / 3));
  for (let start = 0; start < length;) {
    if (!profile[start]) { start++; continue; }
    let end = start + 1, last = start;
    for (; end < length && end - last <= gap; end++) {
      if (profile[end]) last = end;
    }
    end = last + 1;
    const touchesCorner = start <= corner || length - end <= corner;
    const minimumRun = Math.max(8, Math.round(length * (touchesCorner ? 0.014 : 0.075)));
    if (end - start >= minimumRun) {
      const depths = profile.slice(start, end).filter((depth) => depth > 0 && depth <= limit).sort();
      if (depths.length >= 0.65 * (end - start)) {
        const shallow = depths[Math.floor(depths.length * 0.10)];
        const deep = depths[Math.floor(depths.length * 0.90)];
        // Smoothly changing depth is evidence of an uneven paper boundary.
        // A straight printed rule can also meet the frame, with even thickness.
        if (deep - shallow >= Math.max(2, Math.round(deep * 0.14))) {
          for (let i = start; i < end; i++) {
            if (smooth[i] <= limit) fill[i] = smooth[i];
          }
        }
      }
    }
    start = end;
  }
  // Where two sides meet, the outermost rays may stay outside the paper.
  for (const reverse of [false, true]) {
    const at = reverse ? (offset) => length - offset - 1 : (offset) => offset;
    let gapAtCorner = 0;
    while (gapAtCorner < corner && profile[at(gapAtCorner)] > limit) gapAtCorner++;
    if (!gapAtCorner || gapAtCorner === corner || !fill[at(gapAtCorner)]) continue;
    for (let i = 0; i < gapAtCorner; i++) fill[at(i)] = fill[at(gapAtCorner)];
  }
  return fill;
}

function maskScanRim(image) {
  const { data, width, height } = image;
  const shortSide = Math.min(width, height);
  if (shortSide < 32) return image;
  const limit = Math.max(3, Math.min(110, Math.round(shortSide * 0.055)));
  const sides = [
    { length: width, start: 0, along: 1, inward: width },
    { length: height, start: width - 1, along: width, inward: -1 },
    { length: width, start: (height - 1) * width, along: 1, inward: -width },
    { length: height, start: 0, along: width, inward: 1 },
  ];
  const fills = sides.map((side) => scanRimFill(scanRimProfile(data, side, limit), limit));
  for (const [i, side] of sides.entries()) {
    for (const [offset, depth] of fills[i].entries()) {
      const outer = side.start + offset * side.along;
      for (let d = 0; d < depth; d++) data[4 * (outer + d * side.inward) + 3] = 0;
    }
  }
  return image;
}

function scanPaperGrid({ data, width, height }) {
  const tile = Math.max(1, Math.ceil(Math.max(width, height) / 160));
  const columns = Math.ceil(width / tile), rows = Math.ceil(height / tile);
  const samples = new Uint8Array(columns * rows);
  const stride = Math.max(1, Math.floor(tile / 4));
  // Bright samples tend to be paper. Skip the single brightest sample in each
  // tile so that one clipped highlight cannot set the local white level.
  for (let row = 0; row < rows; row++) {
    for (let col = 0; col < columns; col++) {
      let brightest = -1, second = -1;
      for (let y = row * tile; y < Math.min(height, (row + 1) * tile); y += stride) {
        for (let x = col * tile; x < Math.min(width, (col + 1) * tile); x += stride) {
          const pixel = (y * width + x) * 4;
          if (!data[pixel + 3]) continue;
          const light = luminance(data, pixel);
          if (light >= brightest) {
            second = brightest;
            brightest = light;
          } else {
            second = Math.max(light, second);
          }
        }
      }
      if (brightest >= 0) samples[row * columns + col] = second < 0 ? brightest : second;
    }
  }
  // Grayscale closing fills the small dark areas left by text in the grid.
  const radius = Math.max(1, Math.round(Math.min(columns, rows) * 0.027));
  const expanded = paperGridExtrema(samples, columns, rows, radius, Math.max);
  return { tile, columns, rows, paper: paperGridExtrema(expanded, columns, rows, radius, Math.min) };
}

function scanGridColumns(width, columns, tile) {
  const leftColumn = new Uint16Array(width), across = new Float32Array(width);
  for (let x = 0; x < width; x++) {
    const col = Math.max(0, Math.min(columns - 1, (x + 0.5) / tile - 0.5));
    leftColumn[x] = Math.floor(col);
    across[x] = col - leftColumn[x];
  }
  return { leftColumn, across };
}

function interpolateScanRow(grid, columns, rows, tile, y, result) {
  const row = Math.max(0, Math.min(rows - 1, (y + 0.5) / tile - 0.5));
  const top = Math.floor(row), bottom = Math.min(rows - 1, top + 1);
  const down = row - top;
  for (let col = 0; col < columns; col++) {
    const value = grid[top * columns + col];
    result[col] = value + (grid[bottom * columns + col] - value) * down;
  }
}

function cleanScanPage(image) {
  const { data, width, height } = image;
  const { tile, columns, rows, paper } = scanPaperGrid(image);
  const { leftColumn, across } = scanGridColumns(width, columns, tile);
  const background = new Float32Array(columns);
  for (let y = 0; y < height; y++) {
    interpolateScanRow(paper, columns, rows, tile, y, background);
    for (let x = 0; x < width; x++) {
      const pixel = (y * width + x) * 4;
      if (!data[pixel + 3]) {
        data.fill(255, pixel, pixel + 4);
        continue;
      }
      const col = leftColumn[x], base = background[col];
      const localPaper = base + (background[Math.min(columns - 1, col + 1)] - base) * across[x];
      const original = luminance(data, pixel);
      // Limit the lift in regions that are too dark to reliably infer paper.
      const gain = 255 / Math.max(112, localPaper);
      const ink = Math.max(0, 253 - original * gain);
      const light = 255 - ink * (0.48 + 0.90 * ink / (ink + 30));
      const r = data[pixel], g = data[pixel + 1], b = data[pixel + 2];
      const saturation = Math.max(r, g, b) - Math.min(r, g, b);
      // Neutralize near-white paper while retaining the hue of colored marks.
      const color = Math.min(1, Math.max(ink / 40, (saturation - 12) / 36)) * Math.min(gain, 1.35);
      data[pixel] = light + (r - original) * color;
      data[pixel + 1] = light + (g - original) * color;
      data[pixel + 2] = light + (b - original) * color;
    }
  }
  return image;
}

function scanConfidence(value, low, high) {
  const t = Math.max(0, Math.min(1, (value - low) / (high - low)));
  return t * t * (3 - 2 * t);
}

function suppressScanShowThrough(image) {
  const { data, width, height } = image;
  const longSide = Math.max(width, height);
  const tile = Math.max(1, Math.ceil(longSide / 36));
  const columns = Math.ceil(width / tile), rows = Math.ceil(height / tile);
  const ink = new Uint8Array(width * height);
  const printed = new Uint16Array(columns * rows);
  const margin = Math.ceil(Math.min(width, height) * 0.025);
  let definiteInk = 0;
  for (let y = 0; y < height; y++) {
    const row = y * width, gridRow = Math.floor(y / tile) * columns;
    for (let x = 0; x < width; x++) {
      const point = row + x;
      const depth = 255 - luminance(data, 4 * point);
      ink[point] = depth;
      if (depth >= 55) {
        printed[gridRow + Math.floor(x / tile)]++;
        if (x >= margin && x < width - margin && y >= margin && y < height - margin) definiteInk++;
      }
    }
  }
  // A page with only faint marks gives too little evidence to separate print
  // from show-through. Keep the contrast already produced by shadow cleanup.
  if (definiteInk < ink.length * 0.0015) return image;

  // Nearby confirmed print supports small accents and low-contrast headings.
  const tileConfidence = Uint8Array.from(printed, (count) => Math.min(255, 255 * count / (tile * tile * 0.045)));
  const printContext = paperGridExtrema(tileConfidence, columns, rows, 1, Math.max);
  const { leftColumn, across } = scanGridColumns(width, columns, tile);
  const contextRow = new Float32Array(columns);
  const near = Math.max(1, Math.round(longSide / 1000)), far = 3 * near;
  for (let y = 0; y < height; y++) {
    const row = y * width;
    const above = Math.max(0, y - near) * width, below = Math.min(height - 1, y + near) * width;
    const farAbove = Math.max(0, y - far) * width, farBelow = Math.min(height - 1, y + far) * width;
    interpolateScanRow(printContext, columns, rows, tile, y, contextRow);
    for (let x = 0; x < width; x++) {
      const point = row + x, depth = ink[point];
      if (depth <= 2 || depth >= 52) continue;
      const left = ink[row + Math.max(0, x - near)], right = ink[row + Math.min(width - 1, x + near)];
      const up = ink[above + x], down = ink[below + x];
      const adjacent = Math.max(depth, left, right, up, down);
      if (adjacent >= 52) continue;

      const contrast = depth - Math.min(left, right, up, down);
      const wideContrast = depth - Math.min(ink[row + Math.max(0, x - far)],
        ink[row + Math.min(width - 1, x + far)], ink[farAbove + x], ink[farBelow + x]);
      const thinStroke = depth - Math.min((left + right) / 2, (up + down) / 2);
      const edge = scanConfidence(contrast, 6, 16) * scanConfidence(contrast / Math.max(6, wideContrast), 0.54, 0.83);
      const fine = scanConfidence(thinStroke, 4, 12) * scanConfidence(thinStroke / Math.max(6, depth), 0.45, 0.73);
      const pixel = 4 * point, r = data[pixel], g = data[pixel + 1], b = data[pixel + 2];
      const chroma = Math.max(r, g, b) - Math.min(r, g, b);
      const col = leftColumn[x], base = contextRow[col];
      const context = base + (contextRow[Math.min(columns - 1, col + 1)] - base) * across[x];
      const nearPrint = 0.89 * Math.sqrt(context / 255);
      const keep = Math.max(edge, fine, scanConfidence(adjacent, 27, 52), scanConfidence(chroma, 12, 27), nearPrint);
      const retained = 0.10 + 0.90 * keep;
      data[pixel] = 255 - (255 - r) * retained;
      data[pixel + 1] = 255 - (255 - g) * retained;
      data[pixel + 2] = 255 - (255 - b) * retained;
    }
  }
  return image;
}

async function createScanPDF(pdfDocument, pages, recognize) {
  const pdf = await pdfDocument.create();
  pdf.setCreator("StatHop");
  const recognizedPages = [];
  for (const [index, page] of pages.entries()) {
    const jpeg = new Uint8Array(await page.arrayBuffer());
    const image = await pdf.embedJpg(jpeg);
    const scale = 842 / Math.max(image.width, image.height);
    const width = image.width * scale, height = image.height * scale;
    const output = pdf.addPage([width, height]);
    output.drawImage(image, { x: 0, y: 0, width, height });
    const recognized = await recognize?.(jpeg, index, { width: image.width, height: image.height });
    const pageText = scanPageText(recognized);
    if (pageText) {
      const [layer] = await pdf.embedPdf(recognized.pdf, [0]);
      output.drawPage(layer, { x: 0, y: 0, width, height });
      recognizedPages.push(pageText);
    }
  }
  return { bytes: await pdf.save(), textPages: recognizedPages.length, recognizedText: recognizedPages.join("\n\n") };
}

// Change this path together with scannerOCRPath: phones keep these files.
const scanOCRBase = "/scanner-ocr/7.0.0-int/";

// An empty name lets the library pick a build for this phone. WebKit can fault
// inside the SIMD build, so a second attempt uses the plain one in a new worker.
const scanOCRCores = ["", "tesseract-core-lstm.wasm.js"];

// Safari on some iPhones has no Worker inside a worker. The page
// starts the recognition worker on every phone and passes the messages on.
const scanEngines = new Map();
let nextScanEngine = 0;

function startScanEngine(url, failed) {
  const id = ++nextScanEngine;
  const engine = {
    onmessage: null,
    failed,
    postMessage: (message) => self.postMessage({ engine: id, message }),
    terminate() {
      if (scanEngines.delete(id)) self.postMessage({ engine: id, stop: true });
    },
  };
  scanEngines.set(id, engine);
  self.postMessage({ engine: id, url });
  return engine;
}

function scanEngineMessage({ engine: id, message, error }) {
  const engine = scanEngines.get(id);
  if (error) engine?.failed(new Error(error));
  else engine?.onmessage?.({ data: message });
}

function startScanOCR(core, { progress, failed, own }) {
  const base = new URL(scanOCRBase, self.location.origin);
  if (!self.Tesseract) importScripts(new URL("tesseract.min.js", base).href);
  const { Tesseract } = self;
  // The library keeps its worker to itself until it is ready. Hold on to it so
  // that a failed start gives its memory back before the next attempt.
  self.Worker = function (url) {
    const engine = startScanEngine(url, failed);
    own(engine);
    return engine;
  };
  return new Promise((resolve, reject) => {
    Tesseract.createWorker("vie", Tesseract.OEM.LSTM_ONLY, {
      workerPath: new URL("worker.min.js", base).href,
      corePath: new URL(core, base).href,
      langPath: base.href.replace(/\/$/, ""),
      workerBlobURL: false,
      gzip: false,
      cacheMethod: "none",
      logger: progress,
      errorHandler: reject,
    }).then(resolve, reject);
  });
}

function scanErrorDetail(error) {
  return String(error?.message || error || "unknown")
    .replace(/https?:\/\/[^\s']*\//g, "").replace(/\s+/g, " ").trim().slice(0, 140);
}

// Reject when recognition crashes or makes no progress for a minute. The phone
// would otherwise wait for an answer that never comes.
function watchScanOCR(limit = 60000) {
  let timer, reject, worker;
  const broken = new Promise((_, fail) => { reject = fail; });
  broken.catch(() => {});
  const alive = () => {
    clearTimeout(timer);
    timer = setTimeout(() => reject(new Error("no response")), limit);
  };
  alive();
  return {
    alive,
    failed: reject,
    own(started) { worker = started; },
    wait: (task) => Promise.race([task, broken]),
    stop() {
      clearTimeout(timer);
      worker?.terminate();
    },
  };
}

// Recognize every page, starting again in a fresh worker after a failure.
// Pages that were already read are kept.
async function readScanPages(count, start, read, cores = scanOCRCores) {
  const results = [];
  for (const [attempt, core] of cores.entries()) {
    let stage = "start";
    const watch = watchScanOCR();
    try {
      const ocr = await watch.wait(start(core, watch));
      while (results.length < count) {
        stage = "page " + (results.length + 1);
        results.push(await watch.wait(read(ocr, results.length, watch)));
      }
      return results;
    } catch (error) {
      if (attempt === cores.length - 1) throw new Error(stage + ": " + scanErrorDetail(error));
    } finally {
      watch.stop();
    }
  }
}

function scanOCRLines(result) {
  return (result.blocks ?? []).flatMap((block) => block.paragraphs.flatMap((paragraph) => paragraph.lines));
}

function confidentScanWords(lines) {
  return lines.flatMap((line) => line.words).filter(({ text, confidence }) =>
    confidence >= 70 && /[\p{L}\p{N}]/u.test(text)).length;
}

const scanOCRSamples = new Map();

function requestOCRSample(id, index, options) {
  return new Promise((resolve) => {
    scanOCRSamples.set(id, resolve);
    self.postMessage({ id, ocrSample: { index, ...options } });
  });
}

async function recognizeScanPage(ocr, jpeg, { width, height }, resize) {
  const longSide = Math.max(width, height);
  const options = { pdfTextOnly: true };
  const formats = { text: true, pdf: true, blocks: true };
  const { data: original } = await ocr.recognize(jpeg, options, formats);
  const lines = scanOCRLines(original);
  let tallHeading = 0;
  for (const line of lines) {
    const height = line.bbox.y1 - line.bbox.y0;
    if (height >= longSide * 0.05 && line.bbox.x1 - line.bbox.x0 >= height * 3.5 &&
        line.words.length >= 2 && line.words.some((word) => word.confidence < 75)) {
      tallHeading = Math.max(tallHeading, height);
    }
  }
  if (!tallHeading) return original;

  // Try smaller letter sizes on covers with uncertain large print. A
  // high-contrast sample can also separate the print from decorative strokes.
  const mode = lines.length <= 6 ? self.Tesseract.PSM.SINGLE_COLUMN : self.Tesseract.PSM.AUTO;
  const attempts = [{ letterHeight: 72 }, { letterHeight: 61 }];
  if (mode === self.Tesseract.PSM.SINGLE_COLUMN) {
    attempts.push({ letterHeight: 57, highContrast: true });
    if (lines.length >= 2) {
      // Keep the full width of each text row so a retry can recover clipped
      // words, with space for ascenders, descenders, and separated accents.
      const bands = lines.map(({ bbox: { y0, y1 } }) => {
        const padding = (y1 - y0) * 0.12;
        return [Math.max(0, (y0 - padding) / height), Math.min(1, (y1 + padding) / height)];
      }).sort((a, b) => a[0] - b[0]);
      attempts.push({ letterHeight: 61, bands });
    }
  }
  let best = original, bestWords = confidentScanWords(lines);
  let previousScale = 1;
  for (const { letterHeight, highContrast, bands } of attempts) {
    if (bands && best !== original) break;
    const scale = Math.max(800 / longSide, Math.min(0.72, letterHeight / tallHeading));
    if (scale >= 0.85 || (!highContrast && !bands && Math.abs(scale - previousScale) < 0.035)) continue;
    previousScale = scale;
    try {
      const sample = await resize({ maxSide: Math.round(longSide * scale), highContrast, bands });
      if (!sample) return best;
      const { data: retry } = await ocr.recognize(sample, { ...options, tessedit_pageseg_mode: mode }, formats);
      const words = confidentScanWords(scanOCRLines(retry));
      if (retry.confidence >= original.confidence - 4 &&
          (words > bestWords || (words === bestWords && retry.confidence > best.confidence))) {
        best = retry;
        bestWords = words;
      }
    } catch {
      // A failed quality retry leaves the successful recognition available.
    }
  }
  return best;
}

function scanPageText(page) {
  return page?.text?.replace(/\f/g, "\n").trim() || "";
}

function summarizeScanRecognition(results) {
  const recognized = results.map(scanPageText);
  return {
    recognizedText: recognized.filter(Boolean).join("\n\n"),
    missingPages: recognized.flatMap((text, index) => text ? [] : [index + 1]),
  };
}

// Reuse the original recognition (including its invisible PDF layer) for this
// exact page order. The UI invalidates the revision when a page is changed.
let recentRecognition;
async function recognizeScanPages(job) {
  if (recentRecognition?.revision === job.revision) return recentRecognition;
  if (typeof WebAssembly !== "object") throw new Error("scanOCRUnsupported");
  let ocrPage = 0;
  const report = (progress = 0) => self.postMessage({ id: job.id, ocrPage, progress });
  try {
    const results = await readScanPages(job.pages.length, async (core, { alive, failed, own }) => {
      ocrPage = 0;
      report();
      const ocr = await startScanOCR(core, {
        failed,
        own,
        progress(event) {
          alive();
          report(event.status === "recognizing text" ? event.progress : 0);
        },
      });
      await ocr.setParameters({ tessedit_pageseg_mode: self.Tesseract.PSM.AUTO, user_defined_dpi: "220" });
      return ocr;
    }, async (ocr, index, { alive }) => {
      ocrPage = index + 1;
      alive();
      report();
      const jpeg = new Uint8Array(await job.pages[index].arrayBuffer());
      // Recognition geometry uses the exact dimensions of the prepared JPEG.
      const size = job.sizes[index];
      const result = await recognizeScanPage(ocr, jpeg, size, (sample) => requestOCRSample(job.id, index, sample));
      return { text: result.text, pdf: result.pdf };
    });
    const summary = summarizeScanRecognition(results);
    return recentRecognition = { revision: job.revision, results, summary };
  } catch (error) {
    throw Object.assign(new Error("scanOCRFailed"), { detail: scanErrorDetail(error) });
  }
}

async function exportScanPDF(job) {
  if (!self.PDFLib) importScripts("/scanner-pdf.js");
  const recognition = job.searchable ? await recognizeScanPages(job) : null;
  const pdf = await createScanPDF(self.PDFLib.PDFDocument, job.pages, recognition ?
    (_, index) => recognition.results[index] : undefined);
  return { ...pdf, summary: recognition?.summary ?? null };
}

if (typeof importScripts === "function") {
  self.addEventListener("message", async ({ data: job }) => {
    if (job.engine) {
      scanEngineMessage(job);
      return;
    }
    try {
      // The page sends plain bytes; reading a Blob here can fail in WebKit.
      job.pages = job.pages?.map((bytes) => ({ arrayBuffer: async () => bytes }));
      switch (job.type) {
        case "detect":
          self.postMessage({ id: job.id, result: detectScanCorners(job.image) });
          break;
        case "prepare": {
          // Keep fitted areas outside the photograph out of the paper estimate.
          const adjusted = job.corners
            ? maskScanRim(transformScanPage(job.image, job.corners, job.rotation, 0))
            : job.image;
          const result = suppressScanShowThrough(cleanScanPage(adjusted));
          self.postMessage({ id: job.id, result }, [result.data.buffer]);
          break;
        }
        case "read": {
          const { summary } = await recognizeScanPages(job);
          self.postMessage({ id: job.id, result: summary });
          break;
        }
        case "forget":
          recentRecognition = undefined;
          break;
        case "pdf": {
          const result = await exportScanPDF(job);
          self.postMessage({ id: job.id, result }, [result.bytes.buffer]);
          break;
        }
        case "ocrSample": {
          const resolve = scanOCRSamples.get(job.id);
          scanOCRSamples.delete(job.id);
          resolve?.(job.image ? new Uint8Array(job.image) : null);
          break;
        }
      }
    } catch (error) {
      const known = ["scanInvalidCorners", "scanOCRFailed", "scanOCRUnsupported"].includes(error.message);
      self.postMessage({ id: job.id, error: known ? error.message : "scanProcessingFailed",
        detail: known ? error.detail : scanErrorDetail(error) });
    }
  });
}

if (typeof module === "object") {
  module.exports = { detectScanCorners, transformScanPage, maskScanRim, cleanScanPage, suppressScanShowThrough, createScanPDF, summarizeScanRecognition, readScanPages, startScanEngine, scanEngineMessage };
}
