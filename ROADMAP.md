# Comquad Roadmap 

This document outlines the planned evolution of Comquad. Because I believe in the Unix philosophy—*do one thing and do it right*—our goal is to move from a tactical pre-compiler to a pure, lean systemd context orchestrator.

## 📍 Current Horizon: v0.5.x (Systemd-Native Workflow)
*Focus: Rock-solid local container state execution.*
- [x] Strict generation of `.container` files.
- [x] Forced creation of `.volume` units to guarantee data lifecycles.
- [x] Forced creation of `.network` units to ensure inter-container DNS resolution.
- [x] `build:` blocks mapped to native `.build` quadlet units via the compose2quadlet library.

## 🚀 Shipped: v0.1.x - v0.5.x (Context & Secrets)
*Focus: Eliminating friction points and handling advanced Compose features.*
- [x] **Native Secrets Management:** Intercept Compose `secrets:` and inject them cleanly as Podman `Secret=` systemd keys.
- [x] **Native go implementation of compose2quadlet** Replaced podlet with the compose2quadlet Go library for all compose→quadlet transpilation.
- [x] **Jobs, profiles, pseudo-quadlet fallbacks, Cockpit plugin, packaging** — see the changelog.

## 🌐 Long-term Vision: Cross-Platform Native Runtime
*Focus: Universal Compose-to-native-service transpiler, adapting to each platform's native container + service stack.*

**Core concept:** The pseudo-quadlet fallback engine evolves into a platform-agnostic service abstraction layer. The compose→structured-service mapping logic stays the same; only the renderer changes per platform.

**Platform strategy:**

| OS | Container Runtime | Service Management |
|---|---|---|
| Linux | Podman | systemd / quadlet |
| macOS | Apple Containers | launchd |
| Windows | WSLC | native Windows services |

**Key insight:** Each OS uses its own native container runtime and service management stack. No forced cross-platform tool — comquad adapts to what's already there.

**Architectural foundation:** The pseudo-quadlet fallback engine (compose → structured service definition → platform renderer) is the natural first step. Prove the concept on Linux with systemd, then abstract the renderer for other platforms.

**Progressive enhancement:** Older systems get basic functionality via fallback services; newer systems get full native features (quadlet, launchd keep-alive, etc.).

**Value proposition:**
- Developer experience consistency — same `comquad up` workflow everywhere
- No Docker dependency — pure native runtimes
- Unified Compose workflow across Linux / macOS / Windows

## 🌎 Super long in future (possibly never)
- **Have a swarm compatibility** Implement support for Docker Swarm compose syntax, utilizing `Eclipse BlueChi`.

