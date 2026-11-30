self:
{ config, lib, pkgs, ... }:

let
  cfg = config.services.tuxpods;
  inherit (lib) mkEnableOption mkIf mkOption types;
in
{
  options.services.tuxpods = {
    enable = mkEnableOption "the tuxpods AirPods daemon";

    package = mkOption {
      type = types.package;
      default = self.packages.${pkgs.stdenv.hostPlatform.system}.default;
      defaultText = lib.literalExpression "tuxpods.packages.\${system}.default";
      description = "The tuxpods package to run.";
    };

    address = mkOption {
      type = types.nullOr types.str;
      default = null;
      example = "74:15:F5:21:E1:26";
      description = "Only handle this device. The default handles any AirPods.";
    };

    pauseWhen = mkOption {
      type = types.enum [ "both" "either" ];
      default = "both";
      description = "Pause playback when both or either pod is out of the ear.";
    };

    duckConversation = mkOption {
      type = types.bool;
      default = false;
      description = "Lower the volume while someone speaks to you (needs `wpctl`).";
    };

    verbose = mkOption {
      type = types.bool;
      default = false;
      description = "Log at debug level.";
    };
  };

  config = mkIf cfg.enable {
    home.packages = [ cfg.package ];

    # A user service rather than a compositor exec: it restarts on failure and
    # logs to the journal. The daemon idles until BlueZ reports the AirPods.
    systemd.user.services.tuxpods = {
      Unit = {
        Description = "AirPods ear detection, battery and noise control";
        After = [ "graphical-session.target" ];
        PartOf = [ "graphical-session.target" ];
      };

      Service = {
        Type = "simple";
        ExecStart = lib.escapeShellArgs (
          [ (lib.getExe cfg.package) "daemon" "-pause-when" cfg.pauseWhen ]
          ++ lib.optionals (cfg.address != null) [ "-address" cfg.address ]
          ++ lib.optional cfg.duckConversation "-duck"
          ++ lib.optional cfg.verbose "-v"
        );
        Restart = "on-failure";
        RestartSec = 2;
      };

      Install.WantedBy = [ "graphical-session.target" ];
    };
  };
}
