{
  description = "Development shell for xenOs76/docker-images";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-26.11";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs =
    {
      self,
      nixpkgs,
      flake-utils,
    }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = import nixpkgs {
          inherit system;
        };
      in
      {
        devShells.default = pkgs.mkShell {
          packages = with pkgs; [
            actionlint
            cosign
            gnumake
            go
            golangci-lint
            govulncheck
            hadolint
            jq
            kubectl
            markdownlint-cli2
            openssl
            python3
            shellcheck
            trivy
          ];
        };
      }
    );
}

