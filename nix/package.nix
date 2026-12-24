{
  lib,
  stdenv,
  buildGo127Module,
  version ? "dev",
}:

buildGo127Module {
  inherit version;
  pname = "jjui";

  src = lib.fileset.toSource {
    root = ./..;
    fileset = lib.fileset.unions [
      ./../go.mod
      ./../go.sum
      ./../cmd
      ./../internal
      ./../test
    ];
  };
  vendorHash = lib.strings.trim (builtins.readFile ./vendor-hash);
  doCheck = true;
  # TestServerAskpass listens on localhost, which the macOS sandbox blocks
  checkFlags = lib.optionals stdenv.hostPlatform.isDarwin [ "-skip=TestServerAskpass" ];

  ldflags = [
    "-s"
    "-w"
    "-X main.Version=${version}"
  ];

  meta = {
    description = "A Text User Interface (TUI) designed for interacting with the Jujutsu version control system";
    homepage = "https://github.com/idursun/jjui";
    license = lib.licenses.mit;
    maintainers =
      with lib.maintainers;
      [
        adda
        doprz
      ]
      ++ [
        "idursun"
        "vic"
      ];
    platforms = lib.platforms.unix;
    mainProgram = "jjui";
  };
}
