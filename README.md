# AnBB valluvapp — Shared SDK & Domain Models (`shared`)

This repository contains the tenant-facing SDK (`shared/`) and domain data models (`dmodels/`) for **AnBB valluvapp** (`https://github.com/anbbvalluvapp`). It has **zero dependency on core server internals**, allowing both the central server ([valluvapp](https://github.com/anbbvalluvapp/valluvapp)) and out-of-process tenant hook binaries ([example](https://github.com/anbbvalluvapp/example)) to compile against a single, stable contract.

## 📂 Repository Layout

```text
shared/
├── shared/    # Go module valluvapp/shared: base entity types, Interceptor & EntityHook interfaces,
│              # model type registry, delegated logging, and ServeTenantHooks IPC worker runtime
├── dmodels/   # Go module valluvapp/dmodels: domain data models (core, agent, batch, hcpayer,
│              # hcprovider, finrbank) and base resource messages
└── go.work    # Standalone Go workspace for shared/ and dmodels/
```

## 🛠 Workspace Setup

`shared` has zero dependency on core `valluvapp` internals and can be checked out either standalone with a tenant repository or as part of the full 3-repository workspace:

### Tenant-Only Checkout (No `valluvapp` Required)

```bash
mkdir <folder> && cd <folder>
git clone https://github.com/anbbvalluvapp/shared.git
git clone https://github.com/anbbvalluvapp/example.git
cd example && ./buildt.sh all
```

### Full 3-Repository Workspace

```bash
mkdir <folder> && cd <folder>
git clone https://github.com/anbbvalluvapp/valluvapp.git
cd valluvapp && ./setup.sh
```

Or clone all three manually:

```bash
mkdir <folder> && cd <folder>
git clone https://github.com/anbbvalluvapp/shared.git
git clone https://github.com/anbbvalluvapp/valluvapp.git
git clone https://github.com/anbbvalluvapp/example.git
```

Once cloned, build the full stack (server, desktop client, UI, and example tenant hooks) from `<folder>/valluvapp`:

```bash
./vapp.sh build all
```

For full architecture, configuration, and operational documentation, see the main [valluvapp README](https://github.com/anbbvalluvapp/valluvapp#readme).

## 📄 License

Licensed under the **Apache License, Version 2.0** (`Apache-2.0`). See [LICENSE](LICENSE) and [NOTICE](NOTICE) for full terms and attribution notices.

---
© 2026 AnBB (Āṅgirasa, Bārhaspatya, Bhāradvāja) — https://github.com/anbbvalluvapp
