cask "localdevtool" do
  arch arm: "arm64", intel: "x64"

  version "__VERSION__"
  sha256 arm:   "__SHA256_MACOS_ARM64__",
         intel: "__SHA256_MACOS_X64__"

  url "https://github.com/__REPOSITORY__/releases/download/v#{version}/LocalDevTool-#{version}-macos-#{arch}.zip"
  name "LocalDevTool"
  desc "Desktop GUI for S3, DynamoDB and Redis"
  homepage "https://github.com/__REPOSITORY__"

  # Ad-hoc signed: macOS asks once in System Settings > Privacy & Security.
  app "LocalDevTool.app"

  zap trash: [
    "~/Library/Application Support/localdevtool",
    "~/Library/Caches/localdevtool",
    "~/Library/WebKit/io.brein.localdevtool",
  ]
end
