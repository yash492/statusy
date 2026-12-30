# Statusy — UI design

Source of truth for the Statusy dashboard UI, built against **shadcn-svelte** (dark only).

- Live canvas: https://claude.ai/artifact/DxfAeeZotsX1MXoyQw5gYx (private to the owner)
- `screens/*.dc.html` — one file per artboard, exported from that canvas. They render only inside the canvas (they need its `support.js` runtime), so treat them as a reference spec: markup, copy, states and data.
- `screens/canvas.json` — board titles and layout.

## Screens

| # | File | What |
|---|---|---|
| 01 | `ViewV3.dc.html` | View — Services tab (status pill in header, active incidents + upcoming maintenance panels with “View all” drawer, search, table, row menu, remove confirm) |
| 02 | `ViewNotifications.dc.html` | View — Notifications tab |
| 03 | `ViewSettings.dc.html` | View — Settings (general, default view, delete) |
| 04 | `ServiceC.dc.html` | Service detail (alert, 90-day bar, incidents table, ongoing dot + tooltip) |
| 05 | `Incident.dc.html` | Incident detail (details grid, affected components by region, updates) |
| 04b | `ServiceMaint.dc.html` | Service detail — Scheduled Maintenances tab (in-progress row, scheduled, completed) |
| 05b | `Maintenance.dc.html` | Maintenance detail (window, `Progress`, expected impact, components, updates) |
| 06 | `AddService.dc.html` | Add service |
| 07 | `EditService.dc.html` | Edit / remove service |
| 08 | `AddNotification.dc.html` | Add notification |
| 09 | `EditNotification.dc.html` | Edit / delete notification |
| 10 | `NewView.dc.html` | New view |
| 11 | `NewViewEmpty.dc.html` | New view created → empty Services |
| S1–S4 | `Switch*.dc.html` | View switching: drawer open, result, from a detail page, with unsaved changes |
| — | `States*.dc.html` | Edge cases & states for each screen |

## Layout

- No sidebar. Top bar = Statusy logo + view switcher (opens the **Views** sheet on the right).
- View page: header (name, tags, description, primary action) → link tabs **Services / Notifications / Settings** → content.
- Detail and form pages carry breadcrumbs: `View › Section › Item`.
- Refresh marker (refresh icon + "Updates every 30s", tooltip "Last refreshed Xs ago") sits inside the main content: right end of the view tab bar on the Services tab, right end of the breadcrumb row on service detail (both tabs) and incident / maintenance detail. Not on Notifications, Settings or forms.
- Forms: 760px column, numbered sections, sticky footer (status text left, Cancel + primary right).

## View switching

- Switcher opens a right-side Sheet listing views (name + description); **New view** sits at the top.
- Picking a view keeps the current tab (Services/Notifications/Settings). From a service, incident or form page it lands on the new view's Services tab.
- Unsaved form changes → "Switch to X?" alert dialog (Keep editing / Discard and switch).
- Each view has its own URL (`/views/<id>/…`); Statusy remembers the last view.

## shadcn-svelte mapping

| UI | Component |
|---|---|
| Views drawer | `Sheet` (side right, `showCloseButton={false}`, own `Sheet.Close`) |
| View rows in drawer | `Item` (`Item.Title`, `Item.Description`) |
| Section tabs (route links) | `<nav>` of links styled like `Tabs` line variant |
| Incidents / Maintenances | `Tabs` (default) |
| Services / notifications tables | `Table` / `data-table` pattern |
| Row ⋯ menu | `DropdownMenu` — ghost `icon-sm` trigger, Edit, `Separator`, destructive item |
| Remove / delete / leave confirms | `AlertDialog` (Cancel + destructive Action) |
| Service picker | Combobox = `Popover` + `Command` |
| Notification type | `Select` with icon items |
| Notify on, component tree | `Checkbox` (incl. `indeterminate`) |
| All / Choose components | `RadioGroup` choice cards (`Field` + `Label`) |
| Form fields, help, errors | `Field`, `Field.Description`, `Field.Error`, `aria-invalid` |
| Default view toggle | `Switch` |
| Active incidents / Upcoming maintenance (Services tab) | Two side-by-side `Card` panels, 3 rows each (incidents: down pinned first, then latest; maintenance: in progress, then soonest). When a list has more than 3, “View all N” opens a right-side `Sheet` (520px) with the full list, 10 per page, Previous / Next. |
| View status | Header pill next to the view name: red tint + dot, “1 down · 7 of 8 up” |
| Outage banner on service | `Alert` destructive + `Alert.Action` |
| Status / ongoing | `Badge`, pulsing dot + `Tooltip` |
| Empty states | `Empty` (outline) |
| Toasts | Sonner (`toast.success`, action "Undo") |
| Breadcrumbs | `Breadcrumb` (+ `Ellipsis` for long names) |
| Service logos | `Avatar` with initials fallback |
| Loading | `Skeleton`, `Spinner` in buttons |
| Refresh marker | outline pill (`Badge` outline) + lucide `RefreshCw` icon + `Tooltip` |

**Custom (no shadcn-svelte equivalent):** tag input (`InputGroup` + removable `Badge`s), 90-day uptime bar (per-day `Tooltip`), pulsing live dot.

**Still to install** (not in `_ui` yet): `card`, `alert`, `alert-dialog`, `popover`, `command`, `empty`, `field`, `item`, `switch`, `toggle-group`, `avatar`, `spinner` (check `input`).

## Tokens

Dark only, zinc-based.

| Token | Value |
|---|---|
| background | `#09090b` |
| foreground | `#fafafa` |
| muted-foreground | `#9f9fa9` |
| border | `#27272a` |
| table header / selected | `#18181b` |
| destructive (text) | `#ff6467` · fill `#fb2c36` · button `rgba(251,44,54,.2)` |
| `--success` (up) | `#00bc7d` |
| `--warning` (minor) | `#fe9a00` / text `#ffb900` |
| `--info` (maintenance) | `#2b7fff` · text `#51a2ff` · scheduled `#71717a` |
| brand dot | `#a684ff` |

Fonts: Geist (UI), Geist Mono (numbers, times, IDs). Radius 8px controls, 10px cards. Buttons 36px (`default`) / 32px (`sm`).

Add `--success`, `--warning`, `--info` to `layout.css` under `@theme inline`, following the shadcn-svelte custom-color pattern.

## Assumptions

- Status is Up / Down per service; minor incidents keep "Up" with amber subtext.
- Views are the primary model (each has its own services, notifications, settings); tags are stored on a view, not used for grouping. ~10 views max per install.
- A new view starts empty; it is not made default on create.
- Removing a service from a view keeps its incident history.
