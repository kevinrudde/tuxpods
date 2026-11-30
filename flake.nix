{
  description = "AirPods daemon for Linux: ear detection, battery and noise control over AAP";

  inputs.nixpkgs.url = "github:nixos/nixpkgs/nixpkgs-unstable";

  outputs =
    { self, nixpkgs }:
    let
      supportedSystems = [ "x86_64-linux" "aarch64-linux" ];
      forAllSystems = nixpkgs.lib.genAttrs supportedSystems;
      pkgsFor = system: nixpkgs.legacyPackages.${system};
    in
    {
      packages = forAllSystems (system: rec {
        tuxpods = (pkgsFor system).callPackage ./nix/package.nix { };
        default = tuxpods;
      });

      overlays.default = final: _prev: {
        tuxpods = final.callPackage ./nix/package.nix { };
      };

      homeManagerModules.default = import ./nix/home-manager.nix self;

      checks = forAllSystems (system: {
        # Building the package also runs the unit tests.
        package = self.packages.${system}.default;
      });
    };
}
