// Draws the app icon and the disk image background from the app's own typeface.
// Only needed when the design changes: swift packaging/mac/draw.swift
import AppKit
import CoreText

let root = URL(fileURLWithPath: #filePath).deletingLastPathComponent()
let fontFile = root.appendingPathComponent("../../internal/localsites/launchui/mona-sans.woff2")
guard let data = try? Data(contentsOf: fontFile),
      let face = (CTFontManagerCreateFontDescriptorsFromData(data as CFData) as? [CTFontDescriptor])?.first
else { fatalError("Couldn't read Mona Sans") }

func mona(_ size: CGFloat, weight: CGFloat, width: CGFloat) -> NSFont {
    let axes: [Int: CGFloat] = [0x77676874: weight, 0x77647468: width] // wght, wdth
    let shaped = CTFontDescriptorCreateCopyWithAttributes(face, [kCTFontVariationAttribute: axes] as CFDictionary)
    return CTFontCreateWithFontDescriptor(shaped, size, nil) as NSFont
}
func color(_ hex: Int, _ alpha: CGFloat = 1) -> NSColor {
    NSColor(srgbRed: CGFloat(hex >> 16 & 255) / 255, green: CGFloat(hex >> 8 & 255) / 255, blue: CGFloat(hex & 255) / 255, alpha: alpha)
}
func image(_ width: Int, _ height: Int, points: NSSize, _ draw: () -> Void) -> Data {
    let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: width, pixelsHigh: height, bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    bitmap.size = points
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: bitmap)
    draw()
    NSGraphicsContext.restoreGraphicsState()
    return bitmap.representation(using: .png, properties: [:])!
}

// The start of ".start", part way through filling in.
let icon = image(1024, 1024, points: NSSize(width: 1024, height: 1024)) {
    let tile = NSRect(x: 100, y: 100, width: 824, height: 824)
    color(0x1f4a3b).setFill()
    NSBezierPath(roundedRect: tile, xRadius: 185, yRadius: 185).fill()
    let font = mona(680, weight: 600, width: 115)
    let glyphs = CTLineCreateWithAttributedString(NSAttributedString(string: ".s", attributes: [.font: font, .kern: -30]))
    let box = CTLineGetBoundsWithOptions(glyphs, .useGlyphPathBounds)
    let origin = NSPoint(x: tile.midX - box.midX, y: tile.midY - box.midY)
    let context = NSGraphicsContext.current!.cgContext
    func letters(_ ink: NSColor, from: CGFloat, to: CGFloat) {
        context.saveGState()
        context.clip(to: CGRect(x: origin.x + box.minX + box.width * from, y: 0, width: box.width * (to - from), height: 1024))
        let line = CTLineCreateWithAttributedString(NSAttributedString(string: ".s", attributes: [.font: font, .kern: -30, .foregroundColor: ink]))
        context.textPosition = origin
        CTLineDraw(line, context)
        context.restoreGState()
    }
    letters(color(0xe2f4e6), from: -0.1, to: 0.66)
    letters(color(0xe2f4e6, 0.38), from: 0.66, to: 1.1)
}
try! icon.write(to: root.appendingPathComponent("icon.png"))

func background(_ scale: Int) -> Data {
    let size = NSSize(width: 640, height: 400)
    return image(640 * scale, 400 * scale, points: size) {
        color(0xd3e6d4).setFill()
        NSRect(origin: .zero, size: size).fill()
        func centred(_ text: String, _ font: NSFont, _ ink: NSColor, top: CGFloat, kern: CGFloat = 0) {
            let line = NSAttributedString(string: text, attributes: [.font: font, .foregroundColor: ink, .kern: kern])
            line.draw(at: NSPoint(x: (size.width - line.size().width) / 2, y: size.height - top - line.size().height))
        }
        centred("Drag Local Sites to Applications", mona(26, weight: 500, width: 110), color(0x14342a), top: 34, kern: -0.8)
        let arrow = NSBezierPath()
        arrow.move(to: NSPoint(x: 292, y: 208)); arrow.line(to: NSPoint(x: 348, y: 208))
        arrow.move(to: NSPoint(x: 339, y: 217)); arrow.line(to: NSPoint(x: 348, y: 208)); arrow.line(to: NSPoint(x: 339, y: 199))
        arrow.lineWidth = 2; arrow.lineCapStyle = .round; arrow.lineJoinStyle = .round
        color(0x14342a).setStroke(); arrow.stroke()
        let small = mona(13, weight: 400, width: 100)
        centred("The first time you open it, your Mac will stop it. Choose Done, then go to", small, color(0x3f6253), top: 322)
        centred("System Settings, Privacy & Security, and choose Open Anyway.", small, color(0x3f6253), top: 342)
    }
}
try! background(1).write(to: root.appendingPathComponent("background.png"))
try! background(2).write(to: root.appendingPathComponent("background@2x.png"))

// The picture beside the Windows installer's text, at twice its usual size.
let side = image(328, 628, points: NSSize(width: 328, height: 628)) {
    color(0xd3e6d4).setFill()
    NSRect(x: 0, y: 0, width: 328, height: 628).fill()
    let name = NSMutableAttributedString(string: "my-app", attributes: [.foregroundColor: color(0x14342a)])
    name.append(NSAttributedString(string: ".start", attributes: [.foregroundColor: color(0x14342a, 0.5)]))
    name.addAttributes([.font: mona(96, weight: 500, width: 110), .kern: -4], range: NSRange(location: 0, length: name.length))
    let context = NSGraphicsContext.current!.cgContext
    context.translateBy(x: 250, y: 22)
    context.rotate(by: .pi / 2)
    name.draw(at: NSPoint(x: 0, y: -30))
}
try! side.write(to: root.appendingPathComponent("../windows/side.png"))
