# Wintun foreground experiment

This separate Windows executable tests packet ingress with sing-tun's Wintun adapter, gVisor, the in-process sing-box router and the existing AnyConnect bridge. The desktop service and WFP implementation are unchanged. Wintun cannot supply per-process identity. This experiment creates a temporary VPN-only scenario for one private IPv4 prefix using the active VPN line. It does not apply the rest of the saved scenario, application rules or system DNS policies.

## Build

From Git Bash at the repository root with the pinned Go toolchain, run

    bash scripts/prepare-patched-go-mod.sh
    bash scripts/prepare-patched-go-mod.sh --check
    export GOWORK="$(cygpath -w "$PWD/build/patched-go/xdial.work")"
    go test -count=1 -tags with_gvisor,with_utls ./cmd/xdial-wintun
    CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags=-buildid= -tags with_gvisor,with_utls -o build/xdial-wintun.exe ./cmd/xdial-wintun

    git rev-parse HEAD > build/COMMIT.txt
    sha256sum build/xdial-wintun.exe

Use a clean checkout and keep the commit record with the executable. The build omits checkout-dependent Git metadata and the Go build ID so the same source can be compared across hosts.

## Use on a disposable Windows test host

Run the offline check as the owner of a trusted XDial configuration library. Replace both placeholders with a local library path and a private IPv4 network in canonical CIDR notation.

    xdial-wintun.exe -configuration <directory> -route <prefix>

The check loads the user-protected library and examines interface addresses. It creates no adapter and sends no authentication request. It cannot attest that the gateway is reachable. Keep the executable and library under trusted ownership. No password belongs on the command line.

Add '-readiness' for an offline report of whether both account fields are set and the process is elevated. The report contains no field values and does not check credentials with the server.

For a non-interactive test, add '-connect -verify-once' and select a dedicated, unused private IPv4 /32. The command refuses missing saved credentials and existing non-default routes covering that host. After startup it checks the route and session, holds for five seconds, then stops and checks that the adapter and route disappeared. Startup and cleanup take additional time. It sends no probe to the private destination. The same elevation, driver and network limitations apply as for a normal connection.

For a one-time interactive test, select the current IPv4 interface index of the intended network. Check its identity before starting. The first command uses TCP and TLS only and does not need elevation. Run the second from a visible elevated console as the same user.

    xdial-wintun.exe -configuration <directory> -route <private-host>/32 -probe-uplink -uplink <index>
    xdial-wintun.exe -configuration <directory> -route <private-host>/32 -connect -verify-once -prompt -uplink <index>

The second command repeats the source and certificate checks before requesting both fields with console echo off. It ignores stored login fields and never updates the profile. Redirected input or output is rejected. Press Enter after each field. An empty field cancels the test. The selected IPv4 interface is applied to the tunnel sockets and checked again against the original interface and source address. DNS uses the existing system resolver. The index does not identify an SSID. Keep the network unchanged during the test.

Only for a live test, add `-connect` in an elevated console of the same account. The dependency can install the Wintun driver. The command resolves the server before opening the adapter, checks the selected gateway and directly attached networks against the requested range, and refuses insecure certificate settings. An existing protected credential is used when available. Missing fields are requested through masked console input. No credential is saved by the experiment. The gateway must provide an IPv4 endpoint and usable tunnel DNS. Unsupported forms and extra challenges stop the handshake.

Use a narrow destination range that excludes remote management, other VPNs, DNS servers and existing static routes. The local overlap check does not enumerate all such routes. The adapter has a temporary internal link subnet. sing-tun installs the requested capture route, leaves the default route in place and disables DNS takeover. It can flush the Windows DNS cache. IPv6 and other destinations stay outside this experiment. There is no kill switch. Verify the destination with an authorized internal service, then press Ctrl+C. The process also requests cleanup on transport close and does not reconnect. Check that the adapter and capture route have disappeared. Driver removal and cleanup after forced termination are outside this test.

## Verification scope

The portable tests check private ranges, gateway and interface conflicts, generated packet configuration and rejection of unexpected adapter options. On Windows, after building the executable, this test uses a new temporary DPAPI library, checks the offline plan and rejection of the default route, and checks that the encrypted library stays unchanged. It runs without elevation.

    CGO_ENABLED=0 XDIAL_WINTUN_OFFLINE_TEST=1 go test -count=1 -v -tags with_gvisor,with_utls ./cmd/xdial-wintun -run '^TestOfflineCLI$'

The separate Wintun lab workflow opts into a driver test on a disposable Windows runner only. It exercises the client factory with a local TLS server and synthetic credentials, checks a UDP echo through the adapter and CSTP, and checks adapter removal and route withdrawal after a client stop, a gateway disconnect and a timed stop. Each case gets a fresh process and connection. The workflow compares the default IPv4 routes before and after the lab. The temporary certificate is trusted only inside the test child process. This covers neither a production account nor the installed desktop service.

Each Windows lab case samples IPv4 default routes before startup, while connected and after cleanup. It compares route identity, route metric, interface metric mode and the set of routes with the lowest combined route and interface cost. The test reports automatic interface cost changes separately when the lowest-cost set stays the same. It rejects manual changes, a change in the lowest-cost set (including ties), and missing evidence. These snapshots cannot establish which route an individual socket used or the cause of an automatic cost change.

## Experimental notification area panel

The GUI is an optional entry point for the foreground experiment. The installed Windows desktop, service, WFP control plane and profile schema remain unchanged. The experiment covers one private IPv4 host. It does not apply app identity rules, manage system DNS or capture the default route.

Build the separate windowed executable using the prepared workspace above.

    CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags='-buildid= -H windowsgui -X main.trayBuild=1' -tags with_gvisor,with_utls -o build/xdial-wintun-tray.exe ./cmd/xdial-wintun

Double-click the GUI executable as a standard user to open a temporary sample library. The dial simulates its two states here. Changes to samples are discarded on exit. The explicit -tray-preview option also disables opening real libraries. Neither preview loads a user profile or connects automatically.

Click the scenario row (F2) to select, create, rename or change the default line. F2 → 新建场景 previews the active scene, the new single-host VPN and the effect on automatic selection before writing. By default it selects the new scene and disables automatic selection. If a scene is active, choose 仅新建 to keep that scene and its automatic selection setting. Declining returns to the draft. Creation never dials. F2 → 编辑场景 lets you edit a local scene without selecting it or changing automatic mode. When you change the default line of an existing scene, F2 shows the same offline single-host VPN comparison as F6. Declining returns to your draft, including the search and selection. Confirming saves the name and outlet together. A rename alone needs no extra confirmation. A local scene using a subscription default only allows renaming here. Search by scene name, source or default line. Selecting a scene in the main list still switches to it. Subscription scenes remain selectable but cannot be edited or deleted. Select a different scenario before removing the current one. The F2 deletion confirmation shows the original list number and source, mapping count, distinct Wi-Fi count and number of region entries. It flags a region fallback and repeated Wi-Fi conditions without displaying network names or region codes. Shared rules, groups, lines and other scenes remain intact. The line row (F3) shows source, type, status and references. While disconnected, choose 用此线路新建场景 on an enabled line or nonempty enabled group. This opens the F2 form with the exact outlet selected, even after filtering. With an active scene, F3 defaults to 仅新建. You can change the outlet or choose to switch before confirming. To update an existing local scene, choose 设为已有场景的默认出口, search the F2 list and review the old and new outlets and the single-host VPN before saving. Subscription scenes, subscription defaults and unchanged outlets are disabled. The active scene, automatic setting and binding order are preserved. Use 用此线路批量添加规则映射 to append unbound enabled rules to a local scene in F8 order. Existing mappings stay ahead of them. Declining the preview returns to the selected rules. Subscription scenes and scenes with interleaved matching cannot receive new mappings. Choose 将已有映射改用此线路 to replace outlets on existing local mappings, including interleaved ones. The picker excludes unchanged rows and preserves original numbering, conditions and order. Declining the preview keeps the selection. For a supported member, F3 → 加入已有线路组 searches F5 groups and appends the line after confirmation. The first member becomes the default of an empty selector. Existing selections are preserved. Read-only membership, duplicates, cycles and direct paths under automatic groups are blocked. F3 → 设为所在组的固定出口 lists only groups that directly contain the line. It retains F5 numbering, marks the existing fixed choice and previews any switch from automatic selection. The choice does not change the membership list or run a probe. Referencing a subscription line does not edit it. Local VPN lines can be added, edited or disabled. Referenced lines and saved credentials are protected. Other protocols and subscription lines are read-only. A manual selection persists in the opened encrypted library and turns off automatic selection. Connect, switch and edit are distinct actions. Finish disconnection before editing resources.

During ordinary VPN-only connections, F2 compares the saved scenes against the current single-host VPN. A confirmed manual choice with the same enabled, certificate-verifying VPN line ID and endpoint saves only the scene selection and turns off automatic mode. It keeps the same worker, adapter and connection timer. The confirmation checks the library revision, session signals and target interface again before saving. Cancelling discards the choice. A different VPN line, even on the same server, requires a separate manual connection. A scene without a usable VPN cannot be selected live. This action does not replace the running packet rules or apply the full scene. In the sample, create another scene using the sample VPN before toggling the dial to try F2 in memory.

Use the bottom row (F4) to open a trusted local library directory or confirm creation in an existing empty directory. Leave the target blank and choose management only for offline use. For a connection, supply the authorized private host address and uplink. The path, address and index are session settings. From the tray menu, import a trusted local JSON document after checking the source summary. Imports with VPN credentials are refused. An edit based on a stale library requires a refresh.

In F3 or F5, open 查看引用 to see saved direct references. A local default opens the scene editor while disconnected. A mapping or parent group opens its list with the referenced row marked 【引用】. Group numbers match F5. Opening a reference does not switch scenes, select a member or remove a binding. Subscription scene defaults and connected sessions open the read-only mapping view. Download references are informational. A referenced group remains protected from deletion.

Use 搜索引用 in F3, F5 or F8 to filter saved references with space-separated words. F8 → 查看引用场景 shows each mapping separately. Search by scene, outlet, protocol or source. The check mark indicates the active scene. Selecting a result opens F6 with 【引用】 on the original mapping number, even for repeated uses of the same rule. This never activates a scene. Reading references while connected keeps mappings read-only. 清除搜索 restores the full list.

In F5, choose 搜索线路组 and separate keywords with spaces to match a group name, source, fixed outlet or status (自动选择, 订阅, 空组). Clear the search with 清除搜索. Results retain their original numbers. Opening a group does not switch outlets. Groups with a recorded source also show it in the line and outlet pickers. While connected, browsing stays available and edits are disabled.

In F5, choose 自动选择 or open a member and choose 设为固定出口. Review the original group and member numbers, previous choice, reference count and test settings before saving. Automatic mode clears the fixed outlet. Neither action reorders members, changes the active scene or starts a probe. Cancel to keep the current selection. The current choice is disabled.

F5 → 复制线路组 creates a separate local group while disconnected. Review the suggested name and choose 复制. The copy shares the member lines and subgroups, with its own order, enabled state, fixed or automatic selection and valid test interval. It uses the default test URL. Source metadata and custom test addresses stay with the original. Existing scene bindings stay unchanged. The action never runs a test. Subscription groups cannot be copied.

In F5, open a group and choose 复制成员到其他组. Search for a different local destination, then select members from the full source group. Show unavailable entries to check duplicates and nesting restrictions. Review the selection before appending shared references in source order. The source stays unchanged, including when it follows a subscription. An empty destination uses the first copied member as its fixed outlet. Existing groups keep their selection and test settings.

In F5, open a local group member and choose 替换成员. Search eligible lines and groups by name, protocol or source. Numbers match F3. Review the old and new member and the effect on the fixed outlet. Saving replaces one slot and updates its fixed choice together, including in a single-member group. Automatic mode, other slots and the old line itself are preserved. Subscription membership stays read-only.

In F5, select a local group member and choose 移动到指定位置. Search for the member currently at the desired final position by name, protocol or source. Numbers refer to the full group, even when entries are hidden. Review both positions before saving. The other members keep their relative order. A fixed group retains the same outlet even if it originally used the first member implicitly. An automatic group stays automatic without starting a test. Subscription membership and connected sessions are read-only.

F5 → 批量移除成员 starts with the full group. Search within the picker, select matching rows and use 仅看已选 to review selections across searches. The final confirmation includes the removal and remaining counts. A fixed outlet stays protected when there are other members. Referenced groups must retain a member. Emptying an unused automatic group leaves an empty selector draft. A single save preserves the order of remaining members and never deletes the underlying lines or subgroups. Subscription membership and connected sessions remain read-only.

In F5 → 添加线路或组, choose 显示不可添加的原因 to inspect disabled candidates. Select all applies only to eligible search results. A group cannot include its ancestors. An automatic group cannot gain Direct through a nested group, even when editing a fixed subgroup or when Direct is not selected. A group containing Direct cannot switch to automatic mode. These checks run on saved membership and do not start a probe. The shared configuration validator still checks the full batch before saving.

Use F5 to create or rename a line group, add members, reorder them, choose a fixed member or select automatic mode. Removing a group keeps its lines. Empty groups are drafts. A referenced group cannot be deleted. Subscription members remain read-only. You can override the selected outlet and test settings. VPN and Tailscale must be bound directly to a scenario. Automatic groups cannot include Direct, even inside a subgroup. Automatic mode saves a URLTest policy without starting a latency test.

For an unattended installation check, run the GUI as a standard user with only -tray-self-check. This hidden check is isolated from any running tray. For normal use exit the old tray application before launching a new version. It builds the sample catalog, creates the dial icons, a hidden native panel and the F5 demo popup menu, checks the item count, destroys the menu and window and exits. Exit 0 means this offline check passed. It does not display the panel, test mouse input, register a visible tray icon, open real profiles or start a tunnel.

In F5 select a group and open 测速参数 while disconnected. The interval accepts positive sing-box durations up to 30 minutes, the URLTest default idle timeout. Leave it blank for the default interval of 3 minutes. Keep the existing test URL hidden, replace it with an HTTP or HTTPS URL without credentials or a fragment, or restore the default. A fixed selection retains these settings for later use in automatic mode. Saving updates the group configuration only. It does not issue requests, measure latency or change the running route.

Use F5 to preview the whole group (整组测速范围) or only the rows currently matching the search (当前列表测速范围). A matching subgroup contributes its members recursively, including unselected members. Repeated line IDs count once. The whole group ignores the current filter. F3 also offers a preview for all lines. These menus only inspect the catalog snapshot. They never start a probe, select an exit or change the profile.

Only in the sample library, open F5 → 模拟测速任务（离线）. This separate in-memory example has two groups sharing a target. Search for 自动, start 当前列表 (two targets), then 整组 (three) and 单条 (one). Choose 模拟完成 on the shared target to advance all three. Closing the menu preserves jobs and their original counts even when the search changes. Stopping one job keeps targets needed by other jobs. Changing the sample library, opening a real library or exiting clears the demo. Choose 模拟超时 to exercise a failure. Each target shows its last simulated result and local completion time until the next result or a reset. The fixed millisecond values are examples only. The demo makes no network requests and never selects a line.

F3 → 搜索线路 searches displayed names, protocols and sources using space-separated words. Original row numbers stay visible. 当前列表测速范围 previews only matching rows and their expanded members. Choosing 查看引用 on a line lists direct uses in saved scenario defaults, bindings, group membership and rule or subscription downloads. A fixed member is counted once. The list does not describe live traffic. During a connection the browser is read-only. No search or preview downloads resources.

For one saved outlet, use F3 → 单条出口预览, or open 本组单条出口预览 or a member preview in F5. Fixed groups follow their saved selections through nested groups. An implicit first member is used only for a fixed group without an explicit default. An automatic group has no runtime recommendation in this view, so the preview stops without picking a member. Empty, disabled, missing and inconsistent groups also stop the preview. The group search does not change this path. While connected, F5 member previews remain read-only. No preview verifies a live exit or starts a latency test.

Direct and supported proxy lines with a constructible outbound count as standalone candidates. VPN and Tailscale require a connected runtime. Disabled entries, missing or incomplete lines and empty groups are unavailable. Counts describe configuration eligibility only. No address resolution, reachability or latency is inferred.

Use 搜索成员 to filter a group's existing members by name, protocol or source. The original positions remain visible. Move up and down act on the full member order. Use 添加线路或组 to select multiple references while disconnected. Search terms separated by spaces must all match. Selections persist across searches. 全选当前结果 adds visible matches to the selection. 仅看已选 clears the filter and shows all selected members. Cancel or dismiss to discard. Confirm once to append in catalog order, keeping the existing selection. The shared library validates the entire change before saving. A duplicate, cycle, stale snapshot or invalid automatic group prevents the batch from being saved. No connection or latency probe is started.


F2 → 调整场景顺序 swaps a local scene with the neighbor named in the full list, including when search hides that neighbor. Subscription scenes stay in place. If two adjacent scenes share a Wi-Fi trigger, resolve the overlap in F9 before swapping them. Reordering leaves the active ID, automatic mode, region assignments and binding order intact. It does not initiate a connection.

While disconnected, choose F2 → 复制场景, select a local scene and give the copy a distinct name. The copy has its own mapping list and preserves the original match order. Both scenes reference the same rules and lines. Wi-Fi and region triggers stay with the original. Copying leaves the active scene and automatic mode unchanged. Subscription scenes cannot be copied here.

In F2 scene settings and F6 mapping settings, type space-separated search terms above the outlet list. Match a name, protocol or source without changing the saved order. The numbers correspond to F3. If the search hides your current selection, saving is disabled until you select a visible outlet or clear the filter. Clearing the search restores the last selection. Cancelling discards the draft. Saving changes configuration only.

In F6 and F7, use 搜索场景 to find scenes by name, source or default outlet. Separate terms with spaces. The check mark identifies the active scene. Results keep their full F2 numbers. Opening a scene leaves the active scene and automatic mode unchanged. 清除搜索 restores all entries. F7 keeps the filter when entering or leaving 域名与 IP 对比. The source stays visible in mapping and preview titles and in F8 rule references.

F6 previews the single-host VPN before saving a default outlet, adding, moving or removing mappings, or replacing outlets, including batch changes. Reordering can change which bound VPN takes precedence. Removing the last VPN mapping falls back to the default if it is an enabled VPN. Review the current and proposed F3 numbers, names and sources. A mapping can keep a VPN selected even when the default changes. No available VPN means that the saved scene cannot dial in single-host mode. Declining leaves the configuration unchanged. The preview uses the core selection logic offline and does not verify reachability or authentication.

Select the first row 默认出口 in F6 to review the saved path and direct references, even in a scene with no mappings. Choose 更换默认出口 to search enabled lines and nonempty groups. Saving changes only the fallback. It preserves the scene name, activation conditions, automatic selection and mapping order. A bound VPN can still take priority in single-host mode. Connected sessions, subscription scenes and legacy subscription defaults are read-only.

In F6 select a mapping and open 规则详情与引用. While connected or viewing a subscription scene, selecting the mapping offers only rule and outlet inspection. Review the rule type, enabled state, condition counts and how many distinct scenes use it. Search the saved references and jump to the exact mapping without activating its scene. Repeated references count as separate mappings in one scene. The summary omits matching text and download addresses. It describes saved configuration only.

F6 → 出口详情与引用 shows the saved selection path and direct references of the mapped line or group. Fixed groups follow the selected member, including nested groups. The preview stops at an automatic group without guessing a winner. Search the references to locate a mapping or a parent group member. A local scene default opens scene settings when disconnected. Download references remain informational. This view does not check the live route, start a probe or switch scenes.

F6 → 批量添加映射 selects enabled rules across searches, then assigns a single outlet. Select all only includes eligible search results. Rules already bound in this scene and disabled rules are excluded. Use 显示不可添加的原因 to inspect them. The confirmation shows the target and the new positions. Saving appends the selected rules in F8 order after all existing mappings, with no change to the default outlet. The whole batch is rejected if a selection becomes invalid. Connected sessions, subscriptions and imported interleaved match orders do not allow additions.

F6 → 批量移除映射 lets you select rows across searches in a local scene with at least two mappings. Review the original row numbers and remaining count before confirming. Choose No to return to the selected rows. Only the chosen bindings are removed. Shared rules, lines, the default outlet and other scenes stay intact. Removing all bindings leaves the scene default. Interleaved orders, subscription scenes and connected sessions prevent removal. Saving updates the configuration for future connections.

F6 → 批量更换出口 starts from the full scene list. Search by rule or current outlet, select matching rows and review 仅看已选 before choosing one enabled outlet. Numbers refer to the original order, including repeated rule IDs. The confirmation counts actual changes and skips rows already using the target. A single save preserves conditions, interleaved match order and the scene default. Subscription scenes and connected sessions stay read-only. This changes saved configuration only. It may change which VPN is used at the next connection.

F6 → 搜索已有映射 filters existing rows by displayed rule, line, protocol or source. The numbers refer to the original order. 上移 or 下移 swaps a row with its immediate neighbor in the full list. The confirmation shows both entries even when the neighbor is hidden. Search is also available in read-only scenes and during a connection.

In F6, choose a mapping and 移动到指定位置 to move it directly to a final row number. Search for the rule or outlet currently at that position. Moving down places the mapping after that row, moving up places it before that row. Other rows retain their relative order, including hidden results. Review the first match in F7 after saving. This can change the next single-host VPN selection. Connected sessions, subscription scenes and interleaved orders prevent reordering.

F6 → 添加规则映射 initially lists only enabled rules not yet bound in the chosen scene. Search by displayed name or source with space-separated terms. Uncheck 仅看可添加 to see disabled rules and the first mapping that already uses each bound rule. A rule used only in another scene remains available. Numbers match F8, where the same search and 仅看未引用 help locate unused rules. Search never reads matching content or download addresses and never changes the scene.

Use F6 to inspect any scenario without activating it. Add an enabled rule from the library, change the destination, move a binding or remove it while keeping the shared rule. Imported interleaved match orders allow destination changes only. Subscription scenarios are read-only. Both menus allow inspection during a connection. In the sample, create a group with the two sample proxy lines and map the sample network to it. This exercises the editor entirely in memory.

F7 opens a read-only compilation preview for any saved scenario. It runs the shared plan and packet configuration compilers in memory. It shows the default outbound and resolver, the first six outbound rules and the first six DNS decisions, and counts any remaining entries. It does not change the active scenario, download resources, initiate DNS requests, activate the plan or test a connection. The preview does not establish reachability or show which path a live packet took. Unsupported scenarios can fail compilation even when single-target dialing is available.

F8 manages local manual rules while disconnected. Type domain suffixes and IPv4 or IPv6 addresses or networks on separate lines, or separate entries with commas. Internationalized names are converted to ASCII, host addresses become /32 or /128, and duplicates are removed. Enter network addresses without host bits. Wildcards, URLs and ports are rejected. Editing updates the owning source in place. Referenced rules cannot be disabled or deleted. Use the reference list to open the relevant scene mappings without switching scenes. Subscription, grouped, no-resolve and other advanced rules are read-only. Only IPv4 network exclusions support editing in inverted mode.

In F8, select a local manual rule and choose 复制手动规则 while disconnected. Confirm a unique name in the original source. The copy keeps the original domain suffixes, networks, exclusion mode and enabled state. You can edit it independently, even when the original is referenced. Existing scene mappings keep their original rule. Use F6 to bind the copy explicitly.

Create a rule in F8, bind it to an outlet in F6, then use F7 to inspect the compiled preview. A saved rule alone does not route traffic. The lab builds CIDR scenarios through the same editor, mapping and packet compiler as the tray, using synthetic resources.

F9 shows the source, number of distinct nonblank Wi-Fi names and saved region entries for each scene. 搜索场景 matches the scene name or source. 仅看重复条件 shows scenes with repeated Wi-Fi names, including duplicates within one imported scene. Numbers match F2. The full list order still determines the first match. Editing a local scene can resolve a conflict. Validation identifies the input position and conflicting scene number without echoing the Wi-Fi name. Subscription scenes and connected sessions are read-only. Browsing does not authorize or start Wi-Fi observation.

F9 configures automatic scenario selection. Set one Wi-Fi name per line, with a maximum of 32 UTF-8 bytes each. Matching trims surrounding whitespace and is case-sensitive. Names cannot be shared between scenarios. The optional region table accepts two-letter codes and * for other known regions. Offline simulation uses the shared policy, prioritizing Wi-Fi, then region, then retaining the current selection. Simulation does not persist the input, change the selection or read the network. The experiment does not look up an actual exit region.

The automatic preference persists in the opened library. Reading the currently connected WLAN requires a separate explicit F9 action for this session and may trigger Windows location permission. The panel checks approximately every ten seconds while visible and idle. It does not scan for networks or read saved WLAN profiles. An ambiguous or inaccessible WLAN pauses observation. A match saves the scenario without starting a connection. Selecting any scenario manually in F2, including the selected one, disables automatic mode. Switching libraries or exiting clears Wi-Fi observation permission in the tray. Sample mode never reads Wi-Fi. Connected sessions never switch automatically.

The scenario summary presents saved bindings. The single-target worker uses the first enabled VPN binding or the default VPN if no binding selects a VPN. It does not execute the full scenario or switch live sessions. Selecting Direct alone does not enable VPN connection.

For a live test use a trusted local executable, trusted profile directory and the same test host restrictions as above. Start the tray without elevation. Replace the example values with the verified absolute local directory, authorized unused private host route and current uplink index.

    xdial-wintun-tray.exe -tray -configuration "C:\Test\Profiles" -route 10.253.255.241/32 -uplink 7

Left-click the tray icon to show or hide the panel. Select the dial or press Enter or Space to connect or stop. Escape hides the panel and keeps an active session running. The three-dot button and tray context menu offer the same actions and Exit. An explicit Connect starts one copy of the current executable through normal Windows UAC. Use the same account for elevation. After the source and TLS checks, enter both fields manually in Windows Credential UI. Saved profile fields are ignored. The prompt disables persistence. The panel receives no account data. If cancelling during the system prompt, dismiss that prompt as well. No automatic login or retry occurs.

F11 shows the last connection attempt in this tray process. The panel records fixed milestones and relative observation times in memory. Several milestones can arrive together. The ready interval includes any time waiting for shutdown and is not a measurement of traffic. The worker signals successful cleanup only after Stop succeeds and both the temporary adapter and the target route are gone. Missing confirmation after tunnel startup blocks another connection in this tray instance. The report does not attest to server logout, application access or a particular cause of authentication failure.

After reviewing the snapshot, choose whether to export it to a new text file in an existing directory on a local fixed drive. No file is written automatically. The snapshot omits credentials, profile data, network identifiers, file paths, process IDs and raw errors. Opening diagnostics performs no network probes. The Windows lab exercises normal tray stop, parent exit and peer closure with independent readiness and cleanup signals.

The worker signals readiness only after the session starts and it verifies the exact adapter route. It monitors the transport, the route, a Stop event and the original tray process. Closing the tray from Exit requests disconnection and waits for cleanup. A failed cleanup check blocks further connections in that tray instance. Check the adapter and route manually following any crash or unverified cleanup. A session may outlive the panel briefly during startup or stop. Forced termination of the elevated process can prevent cleanup.

The opt-in Windows lab also exercises the worker supervisor with a simulated tray stop signal and a simulated parent exit. These use real Wintun with a loopback gateway. They do not exercise UAC, interactive credentials or the Explorer UI.

The isolated Windows lab also sends a UDP echo to the same private test host in two synthetic scenarios. A matching CIDR selects the VPN in one case. A nonmatching CIDR leaves the VPN default in force in the other. Both fixtures replace the alternative Direct path with rejection for the probe. These cases exercise the shared compiler and packet forwarding in the lab only. They do not test live DNS or enable scenario capture on a user machine.

The scene-reuse lab case checks UDP echo before and after a same-line scene choice with a synthetic library, the same temporary interface and exactly one gateway CONNECT. It also verifies refusal of a different line on the same endpoint. The lab calls the selection logic directly, without interacting with Explorer or a credential prompt.

## Tray traffic

While connected, the dial shows download and upload rates in bytes per second with binary units. The bottom row opens the session totals. The tray menu also keeps the last totals until the next dial or tray exit. Sampling continues while the panel is hidden. Preview mode never reads counters.

The tray reads Windows interface octets about once per second, starting at the first valid sample after readiness. It checks the unique host route, best interface and active XDial adapter, and pins the first adapter identity for the session. Totals cover observed intervals on that adapter, including packet headers. They exclude traffic before the baseline and after the last sample. Missing readings, counter resets and gaps over three seconds leave a dash in place of a rate and mark any accumulated totals as partial. A zero rate requires two valid readings. Statistics stay in memory, outside the diagnostic export. No probes or packet inspection are required.

## Persistent session stability

The tray worker and long-running console client monitor the gateway path, original transport and tunnel route every 300 ms. The tray uses the selected interface even if another default route is preferred. Changes of automatic cost alone do not trigger a handoff. A changed interface, network GUID, source IPv4 or next hop ends the session. Missing tunnel ownership or closed transport also triggers immediate cleanup. No background login, credential replay or silent migration occurs.

For a missing gateway path the worker waits up to eight seconds while the transport and tunnel route remain intact. A tray resume notification or a timer gap over three seconds also triggers revalidation. Two consecutive matches retain the existing session. During revalidation the tray pauses rate sampling and blocks scene changes. After timeout or changed network, reconnect manually. F11 includes the first observed recheck and recovery. These checks use local routing facts and cannot prove remote reachability. The five-second verification command retains its own time limit.

The disposable Windows lab checks echo after 30 seconds idle, injected path loss, path change, transient recovery and a synthetic resume signal. These exercise real local tunnel cleanup without changing the runner's physical network or putting it to sleep.

## One-host network rules

With a saved library, verified private /32 and uplink, choose 按场景网段连接（直连阻断） from the disconnected tray menu for one session. Ordinary dial clicks keep the VPN-only behavior. This opt-in mode accepts enabled manual IPv4 CIDRs in the active scenario and a single certificate-verifying VPN. Direct becomes reject, including the default. Domain, application, compound, group, multiple VPN and unsupported rules stop launch before the credential prompt. The scope never expands to the matched network. F2 shows the active scope while connected. Disconnect before switching scenes.

The tray and worker independently compile the same in-memory projection with core/config and bind the compiled policy and target to the session handoff. Only sing-box matches packets. No system DNS change, proxy fallback or live rules reload occurs. F7 continues to show the full offline preview. The Windows loopback lab exercises a VPN rule hit, a miss to the VPN default and a matched Direct rule blocked with the tunnel still up.

## F7 destination prediction

F7 shows the single-host prediction separately from the full offline scenario. Set a private IPv4 host in F4. Choose any scene in F7 without changing the active scene. The preview uses the same restricted compiler as the tray worker and evaluates the generated address conditions with sing-box in order. It identifies the first matching F6 mapping or the default outcome. Direct becomes reject in this mode, including the default. The ordinary dial remains VPN-only.

A failed eligibility check identifies the first unsupported condition. No probe, DNS request, login or profile write occurs. The prediction cannot establish live reachability. The Windows lab compares a covering network and a host rule in both orders and checks an unmatched destination with a blocked default.

## IPv4 exclusions

In F8 choose 排除所列 IPv4 网段 for a local manual rule containing only IPv4 hosts or networks. This inverts the entire list. A destination inside any listed network skips this binding and continues in F6 order, falling back to the scene default when no binding matches. Outside all listed networks the binding applies. Exclusion alone never selects an outbound. In single-host network mode Direct remains blocked. The ordinary dial is unchanged.

F7 uses the sing-box headless matcher with the compiled inversion flag. It shows the first exclusion skipped and the resulting mapping or default. Mixed, domain, IPv6 and compound exclusions stay read-only and cannot be used in this mode. The Windows lab verifies VPN and reject outcomes on both sides of exclusions, including a later host rule.

## F7 offline domain comparison

Choose 域名与 IP 对比（仅离线） in F7, then a scene. Enter a hostname, a private IPv4 address and optionally a second distinct hostname for that same address. F7 compares each name against the address alone and warns when the two names select different outlets. The output uses A and B without repeating the names. Rule ordering applies even to nested suffixes. Compare the result with a known hostname against the same address alone. The comparison uses the shared compiler and sing-box matcher, without resolving the name, opening a connection or saving inputs. Use separate domain suffix and IPv4 mappings in F6. Direct is represented as reject. Live connections still reject domain mappings.

The disposable Windows lab enables protocol detection only on its numeric test destination. For QUIC Initial, HTTP Host and TLS ClientHello SNI, it checks suffix-first routing, IP-first routing, a nonmatching hostname and missing name information. TCP uses a private in-memory echo peer behind the simulated CSTP gateway. The two allowed TCP cases require an exact payload echo. Blocked TCP cases require a complete client write, closure without a reply, and no target packets at the gateway through EOF. A timeout fails the test.

These checks exercise routing of synthetic bytes. They do not complete an application TLS handshake, query DNS or visit a website. F7 compares two hypothetical inputs and cannot establish that a hostname is visible in real traffic. The Windows dialog test also covers saving and cancelling the fifth F8 field.

### Missing or incomplete host information

F7 compares the predicted outlets, even when different rules select the same outlet. If the domain would be blocked but the address alone would use VPN, the preview warns about this change. Check the later address rules and default outlet. Missing names do not universally imply rejection. The real single-target rule mode continues to reject domain mappings before login.

The in-memory tests force two reads by splitting HTTP Host and TLS SNI inside the name. They also hold the second part back until detection times out and test opaque bytes. The Windows lab repeats this with separate TCP writes or an incomplete stream left open. Its fixture has a blocking address rule. Only the two completed names should reach its echo peer. TCP write boundaries do not guarantee packet boundaries.

### Checking the no-name fallback for one target

F7 now starts the offline comparison with 无域名阻断检查. The check verifies that the plan captures exactly the requested private IPv4 /32. It runs the sing-box matcher on the compiled rules with no hostname. A pass means only that this address would be blocked without a name. A VPN result fails the check even if all typed examples would select VPN. Inspect F6 ordering, exclusions and the default outlet. No settings are rewritten, and live rule mode still rejects domain mappings.

The synthetic domain lab requires this check to pass before enabling protocol detection. It tests an explicit IP reject and a separate scene with only a domain allow rule and a Direct default compiled to reject. The latter exercises HTTP and TLS matches, missing Host, incomplete ClientHello, opaque TCP and a QUIC suffix miss. Detection does not authenticate a website or establish that a hostname is trustworthy.

When comparing two names, F7 distinguishes the same domain mapping, a shared IP mapping, a shared default and different matches with the same outcome. Check F6 order before moving a more specific suffix. The preview models separate flows. It cannot predict requests multiplexed on an existing connection.

The hosted shared-IP lab uses a single tunnel per case. Three independent synthetic QUIC Initial datagrams target the same address and port from distinct sockets. A specific blocked suffix precedes a broader allowed suffix. The two orders are allow/block/allow and block/allow/block. The gateway checks the exact allowed payloads in order through transport closure. This does not enable domain rules for live dialing or perform a QUIC handshake with a website.
