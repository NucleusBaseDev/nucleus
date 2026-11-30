# Nucleus design entry point

The maintained visual source of truth is [Nucleus DESIGN](./_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md). Its Jade Precise structure and Core Glow identity govern all product surfaces. The [experience spine](./_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md) defines behavior.

Theme values are transcribed from the visual spine to the canonical runtime CSS in [tokens.css](./web/src/ui/tokens.css); shared and feature styles consume those semantic variables. The runtime theme adapter is [theme.ts](./web/src/ui/theme.ts). Do not duplicate color values in component styles. The global scrollbar uses the active theme's control-border and box tokens.
