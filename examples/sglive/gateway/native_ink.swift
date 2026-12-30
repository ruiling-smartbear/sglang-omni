import AppKit

enum InkError: Error { case usage, outsideScreens }

enum Mark {
  case circle(CGRect)
  case highlight(CGRect)
  case cursors([CGPoint])

  init(_ arguments: [String], screens: [CGRect] = []) throws {
    let values = try arguments.dropFirst().map { value -> CGFloat in
      guard let number = Double(value), number.isFinite, abs(number) <= 100000 else {
        throw InkError.usage
      }
      return CGFloat(number)
    }
    switch arguments.first {
    case "circle", "highlight":
      guard values.count == 4, values[2] >= 1, values[3] >= 1 else { throw InkError.usage }
      let box = CGRect(x: values[0], y: values[1], width: values[2], height: values[3])
      self = arguments[0] == "circle" ? .circle(box) : .highlight(box)
    case "split":
      guard values.count == 3, (2...12).contains(values[2]), values[2].rounded() == values[2],
        let screen = screens.first(where: { $0.contains(CGPoint(x: values[0], y: values[1])) })
      else { throw InkError.usage }
      let count = Int(values[2])
      let usable = screen.insetBy(dx: 28, dy: 28)
      let radius = min(80, usable.width / 2, usable.height / 2)
      guard radius > 0 else { throw InkError.outsideScreens }
      let center = CGPoint(
        x: min(usable.maxX - radius, max(usable.minX + radius, values[0])),
        y: min(usable.maxY - radius, max(usable.minY + radius, values[1])))
      var points = [CGPoint]()
      for i in 0..<count {
        let angle = 2 * Double.pi * (Double(i) + 0.5) / Double(count)
        points.append(CGPoint(x: center.x + radius * cos(angle), y: center.y + radius * sin(angle)))
      }
      self = .cursors(points)
    case "cursors":
      guard (2...24).contains(values.count), values.count.isMultiple(of: 2) else {
        throw InkError.usage
      }
      self = .cursors(
        stride(from: 0, to: values.count, by: 2).map {
          CGPoint(x: values[$0], y: values[$0 + 1])
        })
    default: throw InkError.usage
    }
  }

  var duration: Double {
    if case .cursors = self { return 1.5 }
    return 2.8
  }

  var bounds: CGRect {
    switch self {
    case .circle(let box):
      return box.insetBy(
        dx: -max(32, box.width * 0.07 + 9), dy: -max(32, box.height * 0.09 + box.width * 0.03 + 16))
    case .highlight(let box): return box.insetBy(dx: -32, dy: -32)
    case .cursors(let points):
      return points.reduce(CGRect.null) {
        $0.union(CGRect(origin: $1, size: CGSize(width: 20, height: 24)))
      }.insetBy(dx: -3, dy: -3)
    }
  }

  // Coordinates run down from the top of the primary display in logical points.
  func frame(on screen: CGRect, primaryTop: CGFloat) -> CGRect {
    let box = bounds.integral
    return screen.intersection(
      CGRect(x: box.minX, y: primaryTop - box.maxY, width: box.width, height: box.height))
  }

  func spread(at time: Double) -> Double {
    let phase = max(0, min(1, time / 0.135, (duration - time) / 0.28))
    return phase * phase * (3 - 2 * phase)
  }

  func draw(_ c: CGContext, time: Double, reduced: Bool = false) {
    c.saveGState()
    defer { c.restoreGState() }
    let alpha = max(0, min(1, (duration - time) / 0.18))
    c.setAlpha(alpha)
    c.beginTransparencyLayer(auxiliaryInfo: nil)
    defer { c.endTransparencyLayer() }
    let blue = NSColor(srgbRed: 0.29, green: 0.66, blue: 0.98, alpha: 1)
    switch self {
    case .highlight(let rect):
      let box = rect.insetBy(dx: -3, dy: -2)
      let radius = min(8, box.height * 0.28)
      let shape = CGPath(
        roundedRect: box, cornerWidth: radius, cornerHeight: radius, transform: nil)
      c.setAlpha(min(1, time / 0.085))
      c.setShadow(offset: .zero, blur: 9, color: blue.withAlphaComponent(0.50).cgColor)
      c.setFillColor(blue.withAlphaComponent(0.24).cgColor)
      c.addPath(shape)
      c.fillPath()
    case .circle(let rect):
      let rx = rect.width * 0.54 + 7
      let ry = rect.height * 0.56 + 5
      let count = Int(160 * min(1, time / 0.22))
      c.setLineCap(.round)
      c.setLineJoin(.round)
      c.setStrokeColor(blue.withAlphaComponent(0.84).cgColor)
      c.setLineWidth(1.9)
      c.beginPath()
      for i in 0...count {
        let u = Double(i) / 160
        let a = 3.93 + u * 7.41
        let x = rx * cos(a) * (1 + 0.027 * sin(a * 2.4))
        let y = ry * sin(a) * (1 + 0.045 * cos(a * 2.5)) - 0.052 * x + 4.6 * u
        let p = CGPoint(x: rect.midX + x, y: rect.midY + y)
        if i == 0 { c.move(to: p) } else { c.addLine(to: p) }
      }
      c.strokePath()
    case .cursors(let points):
      let colors = [0xf28e90, 0xf6af7d, 0xf2ce71, 0x78d0a1, 0x71cedd, 0x85acfc, 0xb595ec]
      let progress = reduced ? 1 : spread(at: time)
      let cluster = points.reduce(CGPoint.zero) { CGPoint(x: $0.x + $1.x, y: $0.y + $1.y) }
      let origin = CGPoint(
        x: cluster.x / CGFloat(points.count), y: cluster.y / CGFloat(points.count))
      for (index, point) in points.enumerated() {
        let color = colors[index % colors.count]
        c.saveGState()
        c.translateBy(
          x: origin.x + (point.x - origin.x) * progress,
          y: origin.y + (point.y - origin.y) * progress)
        c.setFillColor(
          NSColor(
            srgbRed: CGFloat(color >> 16) / 255, green: CGFloat((color >> 8) & 255) / 255,
            blue: CGFloat(color & 255) / 255, alpha: 1
          ).cgColor)
        c.setStrokeColor(NSColor.black.withAlphaComponent(0.76).cgColor)
        c.setLineWidth(1.1)
        c.setLineJoin(.round)
        c.move(to: .zero)
        for p in [
          CGPoint(x: 1, y: 15), CGPoint(x: 5, y: 11), CGPoint(x: 8, y: 17), CGPoint(x: 11, y: 16),
          CGPoint(x: 8, y: 10), CGPoint(x: 14, y: 10),
        ] {
          c.addLine(to: p)
        }
        c.closePath()
        c.drawPath(using: .fillStroke)
        c.restoreGState()
      }
    }
  }
}

final class InkView: NSView {
  override var isFlipped: Bool { true }
  let mark: Mark
  let offset: CGPoint
  let started: Double
  let reduced: Bool
  init(_ mark: Mark, offset: CGPoint, started: Double) {
    self.mark = mark
    self.offset = offset
    self.started = started
    self.reduced = NSWorkspace.shared.accessibilityDisplayShouldReduceMotion
    super.init(frame: .zero)
  }
  required init?(coder: NSCoder) { nil }
  override func draw(_ dirtyRect: NSRect) {
    guard let c = NSGraphicsContext.current?.cgContext else { return }
    c.clear(bounds)
    c.translateBy(x: -offset.x, y: -offset.y)
    mark.draw(
      c, time: max(reduced ? 0.25 : 0, ProcessInfo.processInfo.systemUptime - started),
      reduced: reduced)
  }
}

func display(_ args: [String]) throws {
  let app = NSApplication.shared
  app.setActivationPolicy(.prohibited)
  guard let primaryTop = NSScreen.screens.first?.frame.maxY else { throw InkError.outsideScreens }
  let screens = NSScreen.screens.map { screen in
    CGRect(
      x: screen.frame.minX, y: primaryTop - screen.frame.maxY, width: screen.frame.width,
      height: screen.frame.height)
  }
  let mark = try Mark(args, screens: screens)
  let start = ProcessInfo.processInfo.systemUptime
  let windows = NSScreen.screens.compactMap { screen -> NSPanel? in
    let frame = mark.frame(on: screen.frame, primaryTop: primaryTop)
    guard !frame.isEmpty else { return nil }
    let window = NSPanel(
      contentRect: frame, styleMask: [.borderless, .nonactivatingPanel], backing: .buffered,
      defer: false)
    window.isOpaque = false
    window.isFloatingPanel = true
    window.backgroundColor = .clear
    window.hasShadow = false
    window.hidesOnDeactivate = false
    window.ignoresMouseEvents = true
    window.level = .statusBar
    window.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary, .ignoresCycle]
    window.contentView = InkView(
      mark, offset: CGPoint(x: frame.minX, y: primaryTop - frame.maxY), started: start)
    window.orderFrontRegardless()
    return window
  }
  guard !windows.isEmpty else { throw InkError.outsideScreens }
  let timer = Timer.scheduledTimer(withTimeInterval: 1 / 60, repeats: true) { timer in
    let elapsed = ProcessInfo.processInfo.systemUptime - start
    if elapsed >= mark.duration {
      timer.invalidate()
      for window in windows { window.orderOut(nil) }
      app.stop(nil)
      app.postEvent(
        NSEvent.otherEvent(
          with: .applicationDefined, location: .zero, modifierFlags: [], timestamp: 0,
          windowNumber: 0, context: nil, subtype: 0, data1: 0, data2: 0)!, atStart: true)
    } else if elapsed < 0.28 || elapsed > mark.duration - 0.29 {
      for window in windows { window.contentView?.needsDisplay = true }
    }
  }
  app.run()
  timer.invalidate()
}

func testInk() throws {
  let mark = try Mark(["circle", "-112", "44", "60", "30"])
  let frame = mark.frame(on: CGRect(x: -1920, y: 0, width: 1920, height: 1080), primaryTop: 1080)
  precondition(frame == CGRect(x: -144, y: 974, width: 124, height: 94))
  for bad in [
    ["circle", "2"], ["highlight", "1", "2", "-4", "4"], ["cursors", "nan", "1"],
    ["cursors", "1", "2", "3"], ["cursors"] + Array(repeating: "1", count: 26),
  ] {
    precondition((try? Mark(bad)) == nil)
  }
  let left = CGRect(x: -1440, y: 0, width: 1440, height: 900)
  let split = try Mark(["split", "-1", "0", "4"], screens: [left])
  guard case .cursors(let points) = split, points.count == 4 else { fatalError() }
  precondition(left.contains(split.bounds))
  // Draw the negative-coordinate edge case into a bitmap without opening a window.
  let bitmap = CGContext(
    data: nil, width: 256, height: 256, bitsPerComponent: 8, bytesPerRow: 1024,
    space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
  bitmap.translateBy(x: 256, y: 0)
  split.draw(bitmap, time: 0.5)
  let pixels = bitmap.data!.assumingMemoryBound(to: UInt32.self)
  for row in 0..<2 {
    for column in 0..<2 {
      let start = row * 128 * 256 + column * 128
      precondition(
        (0..<128).contains { y in
          let offset = start + y * 256
          return (0..<128).contains { x in pixels[offset + x] != 0 }
        })
    }
  }
  precondition(
    split.spread(at: 0) == 0 && split.spread(at: 0.5) == 1 && split.spread(at: 1.4) < 0.5
      && split.spread(at: 1.5) == 0)
  for value in ["1", "13", "4.5"] {
    precondition((try? Mark(["split", "-50", "100", value], screens: [left])) == nil)
  }
  let cursor = try Mark(["cursors", "10", "10", "220", "300"])
  precondition(cursor.duration == 1.5 && cursor.bounds.contains(CGPoint(x: 220, y: 300)))
}

do {
  let args = Array(CommandLine.arguments.dropFirst())
  if args == ["--test"] { try testInk() } else { try display(args) }
} catch {
  FileHandle.standardError.write(
    Data(
      "SGLive: \(error). Use circle|highlight x y width height, split x y count, or cursors x1 y1 [x2 y2 ...].\n"
        .utf8))
  exit(2)
}
