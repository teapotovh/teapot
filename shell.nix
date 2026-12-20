let
  pkgs = import <nixpkgs> { config = { allowUnfree = true; }; };
  shellHook = ''
    # fixes libstdc++ issues and libgl.so issues
    LD_LIBRARY_PATH=${pkgs.stdenv.cc.cc.lib}/lib/
    unset SOURCE_DATE_EPOCH
  '';
  bazel = pkgs.writeShellScriptBin "bazel" ''
    exec ${pkgs.steam-run}/bin/steam-run ${pkgs.bazelisk}/bin/bazelisk "$@"
  '';
in pkgs.mkShell {
  buildInputs = with pkgs; [
    bazel

    kubectl
    k9s
    kubeseal

    # only useful to vendor-in some helm charts into our kustomize setup
    kubernetes-helm
  ];
}
