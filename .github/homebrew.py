"""Generate the Kitpick tap formula from a release's SHA256SUMS."""

import re
import sys
from pathlib import Path


def generate(tag, checksums):
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
        raise ValueError(f"Invalid release tag: {tag}")

    hashes = {}
    for line in checksums.splitlines():
        digest, name = line.split()
        if name in hashes or not re.fullmatch("[0-9a-f]{64}", digest):
            raise ValueError(f"Invalid or duplicate checksum for {name}")
        hashes[name] = digest

    lines = [
        "class Kitpick < Formula",
        '  desc "Find, install, and remove command-line tools"',
        '  homepage "https://github.com/Bafomet111/kitpick"',
        f'  version "{tag[1:]}"',
    ]
    for system, platform in [("macos", "darwin"), ("linux", "linux")]:
        lines.extend(["", f"  on_{system} do"])
        for cpu, arch in [("arm", "arm64"), ("intel", "amd64")]:
            archive = f"kitpick-{platform}-{arch}.tar.gz"
            lines.extend([
                f"    on_{cpu} do",
                '      url "https://github.com/Bafomet111/kitpick/releases/download/v#{version}/' + archive + '"',
                f'      sha256 "{hashes[archive]}"',
                "    end",
            ])
        lines.append("  end")

    return "\n".join(lines) + '''

  def install
    bin.install "kitpick"
  end

  test do
    assert_match "kitpick v#{version} ", shell_output("#{bin}/kitpick --version")
  end
end
'''


if __name__ == "__main__":
    tag, sums, destination = sys.argv[1:]
    formula = Path(destination)
    if formula.exists():
        current = re.search(r'^  version "([0-9]+\.[0-9]+\.[0-9]+)"$', formula.read_text(), re.M)
        if not current:
            sys.exit("Cannot determine current formula version")
        if tuple(map(int, current[1].split("."))) > tuple(map(int, tag[1:].split("."))):
            sys.exit("Refusing to downgrade the Homebrew formula")
    formula.write_text(generate(tag, Path(sums).read_text()))
