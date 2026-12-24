# Home Assistant

## MQTT discovery (recommended)

Needs an MQTT broker that Home Assistant is connected to, and Home Assistant 2024.11 or newer.

1. In mini-console open Settings → Home Assistant.
2. Enter the broker address, user name and password, then press Connect.
3. A new device appears in Home Assistant with CPU, GPU, memory, chip temperature, power, free disk space, a problem sensor, and one connectivity sensor per service.

Restart buttons are off by default. Tick individual services under **Services HA may restart** to create them. Anyone who can publish to your broker can then restart those services.

Disconnecting removes the device from Home Assistant.

Example: turn on a fan when the chip is hot. Pick the entities from your own device.

```yaml
automation:
  - alias: Cool the Mac
    triggers:
      - trigger: numeric_state
        entity_id: sensor.mac_mini_chip_temperature
        above: 90
        for: "00:02:00"
    actions:
      - action: switch.turn_on
        target:
          entity_id: switch.desk_fan
```

## Without MQTT

Copy the read-only token from Settings and poll the JSON endpoint:

```yaml
rest:
  - resource: http://MAC_ADDRESS:8780/api/v1/state
    headers:
      Authorization: !secret mini_console_auth   # "Bearer <token>"
    scan_interval: 30
    sensor:
      - name: Mac CPU
        value_template: "{{ value_json.host.cpu_percent }}"
        unit_of_measurement: "%"
      - name: Mac services down
        value_template: "{{ value_json.services_down }}"
```
