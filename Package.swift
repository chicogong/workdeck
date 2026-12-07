// swift-tools-version: 5.9
import PackageDescription

let package = Package(
  name: "WorkDeck", platforms: [.macOS(.v13)],
  dependencies: [
    .package(url: "https://github.com/wiedymi/swift-acp.git", exact: "0.1.0")
  ],
  targets: [
    .executableTarget(
      name: "WorkDeck",
      dependencies: [
        .product(name: "ACPModel", package: "swift-acp")
      ], path: "macos", exclude: ["Info.plist", "WorkDeck.icns"]),
    .testTarget(name: "WorkDeckTests", dependencies: ["WorkDeck"]),
  ]
)
