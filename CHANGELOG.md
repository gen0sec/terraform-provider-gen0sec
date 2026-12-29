## 0.1.0 (December 29, 2026)

FEATURES:

* **New Resource:** `gen0sec_access_rule`
* **New Resource:** `gen0sec_access_rule_list`
* **New Resource:** `gen0sec_waf_rule`
* **New Resource:** `gen0sec_waf_rate_limit_rule`
* **New Resource:** `gen0sec_smart_firewall_rule`
* **New Resource:** `gen0sec_firewall_rule`
* **New Resource:** `gen0sec_firewall_ruleset`: every firewall rule with one name, created, changed and destroyed as one change, so agents never enforce part of it
* **New Resource:** `gen0sec_managed_waf_rule`
* **New Resource:** `gen0sec_managed_smart_firewall_rule`
* **New Resource:** `gen0sec_managed_ids_rule`
* **New Resource:** `gen0sec_managed_fleet_ban_source`
* **New Resource:** `gen0sec_fleet_ban_policy`
* **New Resource:** `gen0sec_tag` (with the `segment` attribute)
* **New Data Source:** `gen0sec_continent`
* **New Data Source:** `gen0sec_agents`
* **New Data Source:** `gen0sec_rule_agent_counts`
* **New Data Source:** `gen0sec_lateral_detections`
* **New Data Source:** a list data source for every resource (`gen0sec_access_rules`, `gen0sec_waf_rules`, ...)
* **New Guide:** Smart firewall expressions: the syntax, every field, and how rules are evaluated
