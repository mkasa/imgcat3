#!/bin/bash
# Print the Homebrew formula for mkasa/homebrew-tap (Formula/imgcat3.rb).
# Usage: scripts/homebrew-formula.sh <tag> <SHA256SUMS file>
set -euo pipefail

tag="$1"
sums="$2"
base="https://github.com/mkasa/imgcat3/releases/download/${tag}"

sha() {
  local s
  s=$(awk -v f="$1" '$2 == f || $2 == "*" f { print $1 }' "$sums")
  if [ -z "$s" ]; then
    echo "no checksum for $1 in $sums" >&2
    exit 1
  fi
  echo "$s"
}

darwin_arm64=$(sha imgcat3-darwin-arm64)
darwin_amd64=$(sha imgcat3-darwin-amd64)
linux_arm64=$(sha imgcat3-linux-arm64)
linux_amd64=$(sha imgcat3-linux-amd64)

cat <<RUBY
class Imgcat3 < Formula
  desc "Display images in the terminal (kitty graphics, iTerm2, sixel; tmux-friendly)"
  homepage "https://github.com/mkasa/imgcat3"
  license "GPL-3.0-only"

  on_macos do
    on_arm do
      url "${base}/imgcat3-darwin-arm64"
      sha256 "${darwin_arm64}"
    end
    on_intel do
      url "${base}/imgcat3-darwin-amd64"
      sha256 "${darwin_amd64}"
    end
  end

  on_linux do
    on_arm do
      url "${base}/imgcat3-linux-arm64"
      sha256 "${linux_arm64}"
    end
    on_intel do
      url "${base}/imgcat3-linux-amd64"
      sha256 "${linux_amd64}"
    end
  end

  def install
    bin.install Dir["imgcat3-*"].first => "imgcat3"
  end

  def caveats
    <<~EOS
      Optional helpers extend the formats imgcat3 can show:
        imagemagick  HEIC, AVIF, SVG, PSD, ICO, JPEG 2000, PDF (with ghostscript)
        graphviz     .dot/.gv diagrams
        plantuml     .puml diagrams
        mermaid-cli  .mmd diagrams
    EOS
  end

  test do
    assert_match "imgcat3 v#{version}", shell_output("#{bin}/imgcat3 --version")
  end
end
RUBY
