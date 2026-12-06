import AppKit
import CoreGraphics

// Shared artwork for the Dock, Finder, and the workspace title bar.
let side = 1024
let space = CGColorSpace(name: CGColorSpace.sRGB)!
let ctx = CGContext(data: nil, width: side, height: side, bitsPerComponent: 8, bytesPerRow: 0,
                    space: space, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
ctx.scaleBy(x: 1, y: -1)
ctx.translateBy(x: 0, y: -CGFloat(side))
func color(_ r: CGFloat, _ g: CGFloat, _ b: CGFloat) -> CGColor {
    CGColor(srgbRed: r/255, green: g/255, blue: b/255, alpha: 1)
}
let box = CGRect(x: 55, y: 55, width: 914, height: 914)
ctx.saveGState()
ctx.addPath(CGPath(roundedRect: box, cornerWidth: 210, cornerHeight: 210, transform: nil))
ctx.clip()
let gradient = CGGradient(colorsSpace: space, colors: [color(88,79,207),color(56,48,147)] as CFArray,
                          locations: [0,1])!
ctx.drawLinearGradient(gradient,start: CGPoint(x:100,y:80),end: CGPoint(x:900,y:940),options:[])
ctx.restoreGState()
func tile(_ coords: [(Int,Int)], _ paint: CGColor) {
    let path = CGMutablePath()
    for (i,p) in coords.enumerated() {
        let v=CGPoint(x:p.0,y:p.1)
        if i==0 { path.move(to:v) } else { path.addLine(to:v) }
    }
    path.closeSubpath()
    ctx.addPath(path)
    ctx.setFillColor(paint)
    ctx.fillPath()
}
// A continuous folded W. The two light faces read as overlapping document edges.
tile([(190,350),(303,300),(418,560),(315,689)],color(248,246,255))
tile([(315,689),(481,349),(592,306),(416,711)],color(205,199,255))
tile([(481,349),(592,306),(694,563),(590,698)],color(250,249,255))
tile([(590,698),(741,366),(848,318),(688,718)],color(174,166,250))
let rep = NSBitmapImageRep(cgImage: ctx.makeImage()!)
try rep.representation(using:.png,properties:[:])!.write(to:URL(fileURLWithPath:CommandLine.arguments[1]))
