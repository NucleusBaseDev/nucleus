# Reconcile: owner login samples vs decisions

Inputs: `imports/login-sample-dark.png`, `imports/login-sample-light.png` (owner's sample, product then named Nucleus).
Checked against: `.memlog.md` (canonical; later override/change entries win) and `.working/round4.html`.

Note: round4.html has no rendered login screen. "Login" appears there only as sample issue/card titles ("Review login mock", "Login page dark theme", "Rate limit the login endpoint"). The login decision is memlog line 79 only; it has not been rendered yet.

## Kept

| Sample element | Carries into design as | Memlog ref |
|---|---|---|
| Split layout (hero panel left, sign-in card right) | Login uses the split layout (first-run wizard does not) | L79, L80 |
| Eyebrow "YOUR WORK HAS A HOME" (letter-spaced small caps) | Kept verbatim as the brand line | L20, L79, L18(f) |
| Headline "PLAN IT / TRACK IT / KNOW IT", KNOW IT in accent | Headline kept | L79 |
| PLAN / TRACK / KNOW icon row | Kept | L79 |
| Giant faded wordmark at the bottom of the hero | Kept, reads NUCLEUS (uppercase) | L79, L29, L19 |
| Rounded sign-in card | Kept; large rounded corners are an app-wide rule | L79, L18(d) |
| Theme toggle | Kept (position not specified) | L79 |
| Password field | Kept | L79 |
| Primary button glow / mint-to-green gradient (light) | Kept as an app-wide trait | L18(e) |
| Dark: deep teal-green background, mint accent | Brand-green dark family (Core Glow dark), not necessarily this exact teal | L12, L18(a), L28 |
| Light: mint-tinted panel, white card | Consistent with L1 "Mist" (soft mint atmosphere, solid white boxes) | L18(b), L66 |

## Changed

| Sample | Decision | Memlog ref |
|---|---|---|
| "Email address" field, `you@company.com` placeholder, mail icon | Username field (placeholder and icon need new copy and a new glyph) | L15, L79 (FR-82) |
| "New to Nucleus? Create an account" | Removed; accounts are created by the owner (UJ-3, Arjun gets an account) | L15, L79, L83 |
| "Forgot password?" link | Removed for now | L79 |
| Nucleus name (wordmark, "Sign in to Nucleus" button, footer) | NUCLEUS; button becomes e.g. "Sign in to NUCLEUS" / "Sign in" | L17, L29 |
| Team-oriented copy ("you@company.com", "team knowledge ... so everyone can move...", "your workspace") | Must suit a solo owner / small team (hobby + small team stakes) | L7 |
| Headline type: heavy, tight display | Not adopted app-wide, but L79 keeps the login headline, so heavy display type stays on login. The title face follows Core Glow | L18(c), L28, L42 |
| Exact mint / teal hexes | Green is fixed, exact hue open; the app palette is jade #0E9F8C (light) / #3BE8B5 (dark) per round 4 | L12, L55, L65 |

## Dropped or uncovered qualitative ideas (surface to owner)

None of these is explicitly covered by the decisions. Each needs an owner call before Finalize.

1. **Connector line between the PLAN/TRACK/KNOW icons** (thin accent line linking the three tiles). L79 keeps the icon row but does not mention the line. **Surface to owner.**
2. **Radial glow in the top-right corner** of the right panel (both themes). This atmosphere is not covered for login. **Surface to owner.**
3. **Sun/moon toggle placement** (top-right corner of the right panel; sun in dark, moon in light). L79 keeps "theme toggle" but not where it sits or which icon it uses. Also, should it offer system mode, given the light/dark/system personal setting (L52)? **Surface to owner.**
4. **Hero subcopy** "Projects, issues, and team knowledge stay connected, so everyone can move from question to decision without losing context." It is team-flavoured and not covered. Keep, rewrite for a solo owner, or drop? **Surface to owner.**
5. **"Welcome back" heading + "Sign in to continue to your workspace."** This is not covered. Also, with org/workspace switchers (L25, L27), is "workspace" the right word? **Surface to owner.**
6. **"Keep me signed in" checkbox.** Not covered by the decisions; it implies a session-length behaviour. **Surface to owner.**
7. **Overall mood**: bold poster-like hero versus the calmer app (Jade/Core Glow). Is that contrast intentional, and should the hero panel use the L1 Mist / Core Glow surfaces? **Surface to owner.**
8. **Small details**: field leading icons (lock), password show/hide eye, the vertical seam between panels, the wordmark's top-to-bottom fade direction, and the button label wording. **Surface to owner.**
9. **Login error / invalid-credential state and rate-limit feedback.** The sample does not show these and the decisions do not cover them. **Surface to owner.**

## Not design: yellow input icons

The yellow face-with-warning icons inside the email and password fields come from a browser password-manager extension that injects them into the screenshot. They are not part of the sample design and should be ignored.
