import SwiftUI

struct ScenarioList: View {
    @EnvironmentObject private var app: AppState

    var body: some View {
        List {
            ForEach(app.profile.scenarios) { scenario in
                let issues = app.configurationIssues(for: scenario)
                NavigationLink {
                    ScenarioDetailView(scenarioID: scenario.id)
                } label: {
                    HStack(spacing: 12) {
                        Image(systemName: scenario.id == app.profile.activeScenarioID ? "checkmark.circle.fill" : "circle")
                            .foregroundStyle(scenario.id == app.profile.activeScenarioID ? .green : .secondary)
                        VStack(alignment: .leading, spacing: 4) {
                            Text(scenario.name)
                            Text(scenarioSummary(scenario))
                                .font(.caption)
                                .foregroundStyle(.secondary)
                            if !issues.isEmpty {
                                Text(app.tr(
                                    "需补齐 \(issues.count) 项配置",
                                    "\(issues.count) setup item(s) required"
                                ))
                                .font(.caption)
                                .foregroundStyle(XDialTheme.warning)
                            }
                        }
                    }
                }
                .swipeActions(edge: .leading, allowsFullSwipe: false) {
                    Button {
                        guard app.canMutateConfiguration else { return }
                        app.profile.activeScenarioID = scenario.id
                        app.save()
                    } label: {
                        Label(app.tr("使用", "Use"), systemImage: "checkmark")
                    }
                    .tint(.green)
                    .disabled(app.hasActiveTunnel || app.isBusy)
                }
                .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                    Button(role: .destructive) {
                        app.deleteScenario(scenario)
                    } label: {
                        Label(app.tr("删除", "Delete"), systemImage: "trash")
                    }
                    .disabled(app.hasActiveTunnel || app.isBusy)
                }
            }
        }
        .xdialGroupedBackground()
        .overlay {
            if app.profile.scenarios.isEmpty {
                ContentUnavailableView(
                    app.tr("暂无场景", "No scenarios"),
                    systemImage: "square.grid.2x2",
                    description: Text(app.tr("点击右上角从模板新建场景。", "Create a scenario from a template."))
                )
            }
        }
    }

    private func scenarioSummary(_ scenario: Scenario) -> String {
        let defaultName: String
        if !scenario.defaultSubscriptionID.isEmpty {
            defaultName = app.profile.subscriptions.first { $0.id == scenario.defaultSubscriptionID }?.name
                ?? app.tr("订阅已删除", "Missing subscription")
        } else if !scenario.defaultLineID.isEmpty {
            defaultName = app.profile.lines.first { $0.id == scenario.defaultLineID }?.name
                ?? app.tr("线路已删除", "Missing line")
        } else {
            defaultName = app.tr("未设置出口", "No default route")
        }
        return app.tr(
            "默认：\(defaultName) · \(scenario.bindings.count) 条规则",
            "Default: \(defaultName) · \(scenario.bindings.count) rules"
        )
    }
}

struct ScenarioAddMenu: View {
    @EnvironmentObject private var app: AppState

    var body: some View {
        Menu {
            ForEach(ScenarioTemplate.allCases, id: \.self) { template in
                Button(templateName(template)) {
                    app.createScenario(from: template, named: templateName(template))
                }
                .disabled(!app.canCreateScenario(from: template)
                    || app.hasActiveTunnel || app.isBusy)
            }
        } label: {
            Image(systemName: "plus")
        }
        .accessibilityLabel(app.tr("添加场景", "Add scenario"))
        .disabled(!app.canMutateConfiguration)
    }

    private func templateName(_ template: ScenarioTemplate) -> String {
        switch template {
        case .overseas: return app.tr("海外", "Overseas")
        case .domestic: return app.tr("国内", "Domestic")
        case .domesticSS: return app.tr("国内 + SS", "Domestic + SS")
        case .blank: return app.tr("空白场景", "Blank Scenario")
        }
    }
}

struct ScenarioDetailView: View {
    @EnvironmentObject private var app: AppState
    @Environment(\.dismiss) private var dismiss
    @AppStorage(ScenarioAutoPilot.autoEnabledKey) private var autoScenario = true
    @State private var editMode: EditMode = .inactive
    let scenarioID: String

    private var canReorderBindings: Bool {
        guard app.canMutateConfiguration,
              let index = scenarioIndex else { return false }
        let scenario = app.profile.scenarios[index]
        return scenario.matchOrder.isEmpty
            && RuleReorderSupport.ordinaryBindings(for: scenario).count > 1
    }

    var body: some View {
        Form {
            if let index = scenarioIndex {
                let scenario = app.profile.scenarios[index]
                let lockedBindings = RuleReorderSupport.lockedBindings(for: scenario)
                let ordinaryBindings = RuleReorderSupport.ordinaryBindings(for: scenario)
                let unboundRules = RuleReorderSupport.unboundRuleSets(
                    in: app.profile.ruleSets,
                    for: scenario
                )

                Section(app.tr("基本信息", "Basics")) {
                    TextField(app.tr("场景名称", "Scenario name"), text: scenarioBinding(\.name, rendered: scenario.name))

                    Picker(app.tr("默认出口", "Default route"), selection: defaultTarget) {
                        targetOptions(
                            selectedTargetID: targetID(
                                lineID: scenario.defaultLineID,
                                subscriptionID: scenario.defaultSubscriptionID
                            ),
                            includeDefault: false
                        )
                    }
                }
                .disabled(app.hasActiveTunnel || app.isBusy)

                Section {
                    WiFiNamesField(
                        placeholder: app.tr("Wi-Fi 名称", "Wi-Fi names"),
                        names: scenarioBinding(\.matchSSIDs, rendered: scenario.matchSSIDs)
                    )
                    .disabled(app.hasActiveTunnel || app.isBusy)
                    Picker(app.tr("VPN 连接方式", "VPN Connection"), selection: wifiVPNMode) {
                        Text(app.tr("自动判断", "Automatic")).tag(WiFiVPNMode.auto)
                        Text(app.tr("始终连接", "Always Connect")).tag(WiFiVPNMode.keep)
                        Text(app.tr("不连接", "Do Not Connect")).tag(WiFiVPNMode.off)
                    }
                    .disabled(app.isBusy)
                    .accessibilityIdentifier("scenario-wifi-vpn-mode")
                } header: {
                    Text(app.tr("自动选择", "Auto Select"))
                } footer: {
                    Text(autoSelectFooter(index))
                }

                Section {
                    if !scenario.matchOrder.isEmpty {
                        VStack(alignment: .leading, spacing: 8) {
                            Text(app.tr("沿用原配置的匹配顺序", "Preserve Source Match Order"))
                                .font(.subheadline)
                            Text(app.tr(
                                "同名规则已归类，交错的匹配顺序仍保留。改用下方顺序后可拖动排序，重叠流量的出口可能改变。",
                                "Conditions are grouped by name while their original priority is retained. Using the order below enables reordering and may change overlapping matches."
                            ))
                            .font(.caption)
                            .foregroundStyle(.secondary)
                            Button(app.tr("改用下方规则顺序", "Use Rule Order Below")) {
                                app.unlockScenarioBindingOrder(scenarioID: scenarioID)
                            }
                            .buttonStyle(.bordered)
                            .controlSize(.small)
                            .accessibilityIdentifier("scenario-bindings-use-explicit-order")
                        }
                        .padding(.vertical, 4)
                    }

                    if lockedBindings.isEmpty && ordinaryBindings.isEmpty {
                        Text(app.tr(
                            "暂无已绑定规则，可在下方选择规则出口。",
                            "No bound rules yet. Pick a route for any rule below."
                        ))
                        .foregroundStyle(.secondary)
                    } else {
                        ForEach(lockedBindings) { binding in
                            let ruleSet = app.profile.ruleSets.first { $0.id == binding.ruleSetID }
                            Picker(selection: bindingTarget(ruleSetID: binding.ruleSetID)) {
                                targetOptions(
                                    selectedTargetID: currentBindingTarget(ruleSetID: binding.ruleSetID),
                                    includeDefault: true,
                                    ruleSetID: binding.ruleSetID
                                )
                            } label: {
                                HStack(spacing: 6) {
                                    Image(systemName: "lock.shield.fill")
                                        .foregroundStyle(Color.accentColor)
                                    Text(ruleSet?.name ?? app.tr("（已删除规则）", "(Deleted rule)"))
                                }
                            }
                            .disabled(true)
                            .deleteDisabled(true)
                            .moveDisabled(true)
                        }

                        ForEach(ordinaryBindings) { binding in
                            let ruleSet = app.profile.ruleSets.first { $0.id == binding.ruleSetID }
                            Picker(selection: bindingTarget(ruleSetID: binding.ruleSetID)) {
                                targetOptions(
                                    selectedTargetID: currentBindingTarget(ruleSetID: binding.ruleSetID),
                                    includeDefault: true,
                                    ruleSetID: binding.ruleSetID
                                )
                            } label: {
                                HStack(spacing: 6) {
                                    Text(ruleSet?.name ?? app.tr("（已删除规则）", "(Deleted rule)"))
                                    if ruleSet?.enabled == false {
                                        Text(app.tr("停用", "Off"))
                                            .font(.caption)
                                            .foregroundStyle(.secondary)
                                    }
                                }
                            }
                            .deleteDisabled(true)
                            .moveDisabled(!canReorderBindings)
                            .swipeActions(edge: .trailing, allowsFullSwipe: false) {
                                Button(role: .destructive) {
                                    removeBinding(ruleSetID: binding.ruleSetID)
                                } label: {
                                    Label(app.tr("移除", "Remove"), systemImage: "minus.circle")
                                }
                                .disabled(app.hasActiveTunnel || app.isBusy)
                            }
                        }
                        .onMove { source, destination in
                            app.moveScenarioOrdinaryBindings(
                                scenarioID: scenarioID,
                                fromOffsets: source,
                                toOffset: destination
                            )
                        }
                    }
                } header: {
                    Text(app.tr("分流绑定", "Rule bindings"))
                } footer: {
                    Text(app.tr(
                        "规则按从上到下的顺序匹配；长按拖动或点右上角「排序」可调整优先级。带锁规则会明确显示 1.0.0.1 的 Direct 绑定，以及 1.1.1.1 选中的非 Direct 验收出口；单出口场景不执行双出口分流验收。",
                        "Rules match from top to bottom. Press and drag or tap Reorder to change priority. Locked rules explicitly show the Direct binding for 1.0.0.1 and the selected non-Direct acceptance route for 1.1.1.1. Dual-route verification is not run in single-route scenarios."
                    ))
                }
                .disabled(app.hasActiveTunnel || app.isBusy)

                if !unboundRules.isEmpty {
                    Section {
                        ForEach(unboundRules) { ruleSet in
                            Picker(selection: bindingTarget(ruleSetID: ruleSet.id)) {
                                targetOptions(
                                    selectedTargetID: currentBindingTarget(ruleSetID: ruleSet.id),
                                    includeDefault: true,
                                    ruleSetID: ruleSet.id
                                )
                            } label: {
                                HStack(spacing: 6) {
                                    if ruleSet.isConnectivityTestRule {
                                        Image(systemName: "lock.shield.fill")
                                            .foregroundStyle(Color.accentColor)
                                    }
                                    Text(ruleSet.name)
                                    if !ruleSet.enabled {
                                        Text(app.tr("停用", "Off"))
                                            .font(.caption)
                                            .foregroundStyle(.secondary)
                                    }
                                }
                            }
                            .disabled(ruleSet.isConnectivityTestRule)
                        }
                    } header: {
                        Text(app.tr("未绑定规则（跟随默认）", "Unbound rules (use default)"))
                    }
                    .disabled(app.hasActiveTunnel || app.isBusy)
                }

                Section {
                    Button {
                        guard app.canMutateConfiguration else { return }
                        app.profile.activeScenarioID = scenarioID
                        app.save()
                    } label: {
                        Label(app.tr("设为当前场景", "Use this scenario"), systemImage: "checkmark.circle")
                    }
                    .disabled(app.profile.activeScenarioID == scenarioID
                        || app.hasActiveTunnel || app.isBusy)
                }

                Section {
                    Button(app.tr("删除场景", "Delete Scenario"), role: .destructive) {
                        guard let currentIndex = scenarioIndex else { return }
                        let scenario = app.profile.scenarios[currentIndex]
                        app.deleteScenario(scenario)
                        dismiss()
                    }
                    .disabled(app.hasActiveTunnel || app.isBusy)
                }
            } else {
                ContentUnavailableView(app.tr("场景已删除", "Scenario deleted"), systemImage: "trash")
            }
        }
        .xdialGroupedBackground()
        .navigationTitle(app.tr("编辑场景", "Edit Scenario"))
        .toolbar {
            if canReorderBindings {
                ToolbarItem(placement: .topBarTrailing) {
                    Button(editMode.isEditing ? app.tr("完成", "Done") : app.tr("排序", "Reorder")) {
                        withAnimation {
                            editMode = editMode.isEditing ? .inactive : .active
                        }
                    }
                    .accessibilityIdentifier("scenario-bindings-reorder-toggle")
                }
            }
        }
        .environment(\.editMode, $editMode)
        .onChange(of: canReorderBindings) { _, allowed in
            if !allowed && editMode.isEditing {
                editMode = .inactive
            }
        }
        .onDisappear { app.save() }
    }

    @ViewBuilder
    private func targetOptions(
        selectedTargetID: String,
        includeDefault: Bool,
        ruleSetID: String = ""
    ) -> some View {
        let availableLines = app.profile.lines.filter {
            let usable = includeDefault
                ? app.isUsableRouteLine($0)
                : app.isUsableDefaultRouteLine($0)
            return usable
        }
        let availableSubscriptions = app.profile.subscriptions.filter(app.isUsableSubscription)
        let availableIDs = Set(
            availableLines.map { "port:\($0.id)" }
                + availableSubscriptions.map { "sub:\($0.id)" }
        )
        if includeDefault {
            if ruleSetID == RuleSet.connectivityOutboundID && selectedTargetID.isEmpty {
                Text(app.tr("不适用（单出口）", "Not applicable (single route)")).tag("")
            } else {
                Text(app.tr("跟随默认", "Use default")).tag("")
            }
        } else {
            Text(app.tr("未设置", "Not set")).tag("")
        }

        ForEach(availableLines) { line in
            Label(line.name, systemImage: lineSymbol(line.type))
                .tag("port:\(line.id)")
        }

        if !availableSubscriptions.isEmpty {
            Divider()
            ForEach(availableSubscriptions) { subscription in
                Label(
                    "\(subscription.name) (\(subscription.lines.count))",
                    systemImage: "antenna.radiowaves.left.and.right"
                )
                .tag("sub:\(subscription.id)")
            }
        }

        if !selectedTargetID.isEmpty && !availableIDs.contains(selectedTargetID) {
            Divider()
            Text(app.tr("当前出口不可用", "Current route unavailable"))
                .tag(selectedTargetID)
        }
    }

    private var scenarioIndex: Int? {
        app.profile.scenarios.firstIndex { $0.id == scenarioID }
    }

    private var wifiVPNMode: Binding<WiFiVPNMode> {
        Binding(
            get: { WiFiVPNModes.mode(for: scenarioID) },
            set: { app.setWiFiVPNMode($0, for: scenarioID) }
        )
    }

    /// 说明登记 Wi-Fi 的作用，以及在这些 Wi-Fi 上 VPN 会怎样。
    private func autoSelectFooter(_ index: Int) -> String {
        let mode = WiFiVPNModes.mode(for: scenarioID)
        let decision = app.wifiVPNPolicy.scenario(scenarioID)
        let effect: String
        switch mode {
        case .auto:
            effect = decision?.directOnly == true
                ? app.tr("此场景全部直连，自动选择时不连接 VPN。", "All traffic goes direct. The VPN stays off when selected automatically.")
                : app.tr("只有全部直连的场景才会自动断开 VPN。", "Only direct-only scenarios automatically disconnect the VPN.")
        case .keep:
            effect = app.tr("即使全部直连也保持 VPN 连接。手动断开后不会自动连接。",
                            "Stay connected even when all traffic goes direct. Disconnecting manually stops automatic connections.")
        case .off:
            effect = app.tr("不连接 VPN，场景中依赖 VPN 的规则不会生效。",
                            "The VPN stays off. Rules that require it will not apply.")
        }
        let condition: String
        if app.profile.scenarios[index].matchSSIDs.isEmpty {
            condition = app.tr("请先登记 Wi-Fi。仅按地点或地区选择时，系统不会自动断开 VPN。",
                               "Add a Wi-Fi name first. A location or region match alone cannot disconnect the VPN.")
        } else if decision?.wifi.isEmpty == true {
            condition = app.tr("这些 Wi-Fi 已由排在前面的场景使用。", "Earlier scenarios already use these Wi-Fi names.")
        } else if !autoScenario {
            condition = app.tr("请先开启首页的「自动选场景」。", "Turn on Auto Select on the home screen.")
        } else if !app.systemOnDemandEnabled {
            condition = app.tr("请先开启设置里的「换网络后自动连回」。", "Turn on Reconnect when the network changes in Settings.")
        } else {
            condition = app.tr("仅在自动匹配上述 Wi-Fi 时生效。多个名称用逗号隔开，区分大小写。",
                               "Applies when these Wi-Fi names match automatically. Separate names with commas. Matching is case-sensitive.")
        }
        return effect + "\n" + condition
    }

    private func scenarioBinding<T>(
        _ keyPath: WritableKeyPath<Scenario, T>,
        rendered: T
    ) -> Binding<T> {
        identifiedItemBinding(
            id: scenarioID,
            in: { app.profile.scenarios },
            rendered: rendered,
            read: { $0[keyPath: keyPath] },
            write: { index, value in
                guard !app.hasActiveTunnel, !app.isBusy else { return }
                app.profile.scenarios[index][keyPath: keyPath] = value
                app.save()
            }
        )
    }

    private var defaultTarget: Binding<String> {
        Binding(
            get: {
                guard let index = scenarioIndex else { return "" }
                return targetID(
                    lineID: app.profile.scenarios[index].defaultLineID,
                    subscriptionID: app.profile.scenarios[index].defaultSubscriptionID
                )
            },
            set: { selectedTargetID in
                guard !app.hasActiveTunnel, !app.isBusy,
                      let index = scenarioIndex else { return }
                if selectedTargetID.isEmpty {
                    app.profile.scenarios[index].defaultLineID = ""
                    app.profile.scenarios[index].defaultSubscriptionID = ""
                } else {
                    app.profile.scenarios[index].defaultTargetID = selectedTargetID
                }
                app.save()
            }
        )
    }

    private func bindingTarget(ruleSetID: String) -> Binding<String> {
        Binding(
            get: { currentBindingTarget(ruleSetID: ruleSetID) },
            set: { selectedTargetID in
                app.setScenarioBindingTarget(
                    scenarioID: scenarioID,
                    ruleSetID: ruleSetID,
                    targetID: selectedTargetID
                )
            }
        )
    }

    private func removeBinding(ruleSetID: String) {
        app.removeScenarioBinding(scenarioID: scenarioID, ruleSetID: ruleSetID)
    }

    private func currentBindingTarget(ruleSetID: String) -> String {
        guard let scenarioIndex,
              let binding = app.profile.scenarios[scenarioIndex].bindings.first(where: { $0.ruleSetID == ruleSetID }) else {
            return ""
        }
        return targetID(lineID: binding.lineID, subscriptionID: binding.subscriptionID)
    }

    private func targetID(lineID: String, subscriptionID: String) -> String {
        if !subscriptionID.isEmpty { return "sub:\(subscriptionID)" }
        if !lineID.isEmpty { return "port:\(lineID)" }
        return ""
    }
}

/// 逗号分隔的 Wi-Fi 名称输入框。输入时不回写文字，免得刚打的逗号被吃掉。
private struct WiFiNamesField: View {
    let placeholder: String
    @Binding var names: [String]
    @State private var text = ""

    var body: some View {
        TextField(placeholder, text: $text)
            .textInputAutocapitalization(.never)
            .autocorrectionDisabled()
            .onAppear { text = names.joined(separator: ", ") }
            .onChange(of: text) { _, value in
                let parsed = value
                    .split(whereSeparator: { $0 == "," || $0 == "，" })
                    .map { $0.trimmingCharacters(in: .whitespaces) }
                    .filter { !$0.isEmpty }
                if parsed != names { names = parsed }
            }
    }
}
