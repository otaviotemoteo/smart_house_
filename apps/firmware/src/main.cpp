// Smart Home ESP32 firmware.
//
// Job: connect to Wi-Fi + MQTT, listen for "on"/"off" commands on the cmd
// topic, drive the relay, and confirm every change on the state topic.
// The backend treats the state topic as the single source of truth — the relay
// state only counts once this firmware confirms it.
//
// All tunables (credentials, broker, pins, identity) live in include/config.h
// — copy include/config.h.example and edit; never hardcode values here.

#include <Arduino.h>
#include <WiFi.h>
#include <PubSubClient.h>
#include <ArduinoJson.h>
#include "config.h"

// Topics are assembled at compile time from the identity in config.h:
// adjacent string literals concatenate, so "home/" "demo" "/light/cmd" becomes
// one constant — zero RAM used at runtime.
#define TOPIC_CMD   "home/" ROOM "/" DEVICE_ID "/cmd"
#define TOPIC_STATE "home/" ROOM "/" DEVICE_ID "/state"
// Broker client ids must be unique — derive one from the device identity.
#define MQTT_CLIENT_ID "esp32-" ROOM "-" DEVICE_ID

// PubSubClient rides on top of a plain TCP client provided by the Wi-Fi stack.
WiFiClient wifiClient;
PubSubClient mqttClient(wifiClient);

// Current relay state; published (retained) to the broker on every change.
bool relayOn = false;

// Timekeeping for the non-blocking status-LED blink while disconnected.
unsigned long lastBlinkMs = 0;
bool ledOn = false;

// Pacing for MQTT reconnect attempts — one try every 5s, not a tight loop
// (per the error strategy in docs/ARCHITECTURE.md).
unsigned long lastMqttAttemptMs = 0;
const unsigned long MQTT_RETRY_INTERVAL_MS = 5000;

// Publishes the current relay state as {"device":"light","state":"on"}.
void publishState() {
  JsonDocument doc;
  doc["device"] = DEVICE_ID;
  doc["state"] = relayOn ? "on" : "off";

  // 96 bytes comfortably fits the payload; serializeJson truncates safely.
  char payload[96];
  serializeJson(doc, payload, sizeof(payload));

  // retained=true: the broker stores the last state, so a restarting backend
  // learns the current state immediately instead of waiting for a change.
  mqttClient.publish(TOPIC_STATE, payload, true);
  Serial.printf("state published: %s\n", payload);
}

// Switches the relay and confirms the new state to the broker.
void applyRelay(bool on) {
  relayOn = on;
  // TODO(hardware): assumes an active-HIGH relay module. Many cheap boards are
  // active-LOW — if yours switches inverted, swap HIGH/LOW here.
  digitalWrite(RELAY_PIN, on ? HIGH : LOW);
  publishState();
}

// Callback for every message on subscribed topics (we only subscribe to cmd).
void onMqttMessage(char* topic, byte* payload, unsigned int length) {
  // MQTT payloads are NOT null-terminated — copy into a bounded buffer first.
  char cmd[8] = {0};
  if (length >= sizeof(cmd)) {
    Serial.printf("cmd too long (%u bytes), ignoring\n", length);
    return;
  }
  memcpy(cmd, payload, length);
  Serial.printf("cmd received on %s: %s\n", topic, cmd);

  if (strcmp(cmd, "on") == 0) {
    applyRelay(true);
  } else if (strcmp(cmd, "off") == 0) {
    applyRelay(false);
  } else {
    // Unknown commands are ignored on purpose — never guess with hardware.
    Serial.println("unknown command, ignoring");
  }
}

// Blocks until Wi-Fi associates, blinking the status LED as a visual heartbeat.
// Blocking is acceptable: nothing the firmware does works without Wi-Fi.
void connectWiFi() {
  Serial.printf("connecting to wifi '%s'...\n", WIFI_SSID);
  WiFi.mode(WIFI_STA); // station mode — join a network, don't create one
  WiFi.begin(WIFI_SSID, WIFI_PASSWORD);

  while (WiFi.status() != WL_CONNECTED) {
    ledOn = !ledOn;
    digitalWrite(STATUS_LED_PIN, ledOn ? HIGH : LOW);
    delay(250); // slow blink = "trying to reach Wi-Fi"
  }
  Serial.printf("wifi connected, ip=%s\n", WiFi.localIP().toString().c_str());
}

// One MQTT connection attempt. Returns true when connected + subscribed.
bool connectMqtt() {
  Serial.printf("connecting to mqtt %s:%d...\n", MQTT_BROKER, MQTT_PORT);

  bool ok;
  if (strlen(MQTT_USER) > 0) {
    // Production broker with authentication (docs/DEPLOYMENT.md).
    ok = mqttClient.connect(MQTT_CLIENT_ID, MQTT_USER, MQTT_PASSWORD);
  } else {
    // Anonymous local dev broker (mosquitto.conf allows it).
    ok = mqttClient.connect(MQTT_CLIENT_ID);
  }
  if (!ok) {
    // state() maps to PubSubClient error codes (-4..5) — useful on serial.
    Serial.printf("mqtt connect failed, rc=%d\n", mqttClient.state());
    return false;
  }

  // (Re)subscribe on every connect: broker-side subscriptions die with the
  // session. QoS 1 = commands are delivered at least once.
  mqttClient.subscribe(TOPIC_CMD, 1);
  Serial.printf("mqtt connected, subscribed to %s\n", TOPIC_CMD);

  // Announce current state right away so backend/broker sync from second zero.
  publishState();
  return true;
}

void setup() {
  Serial.begin(115200);

  pinMode(RELAY_PIN, OUTPUT);
  pinMode(STATUS_LED_PIN, OUTPUT);
  digitalWrite(RELAY_PIN, LOW); // boot with the load OFF — safe default

  connectWiFi();

  mqttClient.setServer(MQTT_BROKER, MQTT_PORT);
  mqttClient.setCallback(onMqttMessage);
  connectMqtt(); // first attempt now; loop() paces any retries
}

void loop() {
  // Wi-Fi dropped? Reconnect before anything else (MQTT rides on it).
  if (WiFi.status() != WL_CONNECTED) {
    Serial.println("wifi lost, reconnecting...");
    connectWiFi();
  }

  if (!mqttClient.connected()) {
    unsigned long now = millis();

    // Fast blink = Wi-Fi up but broker unreachable.
    if (now - lastBlinkMs >= 250) {
      lastBlinkMs = now;
      ledOn = !ledOn;
      digitalWrite(STATUS_LED_PIN, ledOn ? HIGH : LOW);
    }

    // Paced retry — at most one attempt every MQTT_RETRY_INTERVAL_MS.
    if (now - lastMqttAttemptMs >= MQTT_RETRY_INTERVAL_MS) {
      lastMqttAttemptMs = now;
      connectMqtt();
    }
    return; // skip mqtt processing until connected
  }

  // Solid LED = fully connected and operational.
  digitalWrite(STATUS_LED_PIN, HIGH);

  // Pumps the MQTT machinery: receives commands (→ onMqttMessage), sends
  // keepalives. Must run every loop iteration or the broker drops us.
  mqttClient.loop();
}
