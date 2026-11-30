{ lib, buildGoModule }:

let
  # The release PR rewrites CHANGELOG.md, so its top entry is the version.
  changelogVersion =
    let
      versions = lib.filter (m: m != null) (
        map (builtins.match "## .([0-9][0-9.]*).*") (
          lib.splitString "\n" (builtins.readFile ../CHANGELOG.md)
        )
      );
    in
    if versions == [ ] then "0.0.0" else lib.head (lib.head versions);
in
buildGoModule {
  pname = "tuxpods";
  version = changelogVersion;

  src = lib.fileset.toSource {
    root = ../.;
    fileset = lib.fileset.unions [
      ../go.mod
      ../go.sum
      ../cmd
      ../internal
    ];
  };

  # Update with `mise run nix-hash` after changing go.mod or go.sum.
  vendorHash = "sha256-fQphtQ8Mzl1GG6sT/7cWE5zaZtmRAiNQmquvyVTwGlE=";

  subPackages = [ "cmd/tuxpods" ];

  env.CGO_ENABLED = 0;

  ldflags = [
    "-s"
    "-w"
    "-X main.version=${changelogVersion}"
  ];

  meta = {
    description = "AirPods daemon: ear detection, battery and noise control over AAP";
    homepage = "https://github.com/kevinrudde/tuxpods";
    platforms = lib.platforms.linux;
    mainProgram = "tuxpods";
  };
}
