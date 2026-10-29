schema_version = 1

project {
  license        = "MPL-2.0"
  copyright_holder = "Gen0Sec"
  copyright_year = 2026

  header_ignore = [
    # examples used within documentation (prose)
    "examples/**",

    # generated documentation
    "docs/**",
    "templates/**",

    # GoReleaser tooling configuration
    ".goreleaser.yml",
  ]
}
