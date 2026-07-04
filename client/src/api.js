let BASE_URL = "http://localhost:8080";

export function setBaseUrl(url) {
  BASE_URL = url;
}

let token = localStorage.getItem("streamnest_token") || null;
let isOwner = localStorage.getItem("streamnest_is_owner") === "true";

export function setToken(t) {
  token = t;
  localStorage.setItem("streamnest_token", t);
}

export function getToken() {
  return token;
}

export function setIsOwner(val) {
  isOwner = val;
  localStorage.setItem("streamnest_is_owner", val ? "true" : "false");
}

export function getIsOwner() {
  return isOwner;
}

export function logout() {
  token = null;
  isOwner = false;
  localStorage.removeItem("streamnest_token");
  localStorage.removeItem("streamnest_is_owner");
}

async function request(path, options = {}) {
  const headers = {
    ...(options.headers || {}),
  };
  if (token) headers["Authorization"] = `Bearer ${token}`;

  try {
    const res = await fetch(`${BASE_URL}${path}`, { ...options, headers });

    if (res.status === 401) {
      logout();
      throw new Error("Session expired, please log in again");
    }
    if (!res.ok) {
      const text = await res.text();
      throw new Error(text || `Request failed: ${res.status}`);
    }
    return res;
  } catch (err) {
    if (err.name === "TypeError" || err.message === "Failed to fetch") {
      throw new Error("Server is unreachable. Please check if the server is running.");
    }
    throw err;
  }
}

function getOrCreateDeviceId() {
  let id = localStorage.getItem("streamnest_device_id");
  if (!id) {
    id = crypto.randomUUID();
    localStorage.setItem("streamnest_device_id", id);
  }
  return id;
}

function guessDeviceLabel() {
  const ua = navigator.userAgent;
  const browser = ua.includes("Firefox") ? "Firefox" : ua.includes("Edg") ? "Edge" : ua.includes("Chrome") ? "Chrome" : "Browser";
  const os = ua.includes("Windows") ? "Windows" : ua.includes("Mac") ? "macOS" : ua.includes("Linux") ? "Linux" : "Unknown OS";
  return `${browser} on ${os}`;
}

export async function login(username, password) {
  try {
    const res = await fetch(`${BASE_URL}/login`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify({
        Username: username,
        Password: password,
        DeviceID: getOrCreateDeviceId(),
        DeviceLabel: guessDeviceLabel(),
      }),
    });
    if (!res.ok) throw new Error("Invalid username or password");
    const data = await res.json();
    setToken(data.token);
    setIsOwner(data.isOwner);
    return data;
  } catch (err) {
    if (err.name === "TypeError" || err.message === "Failed to fetch") {
      throw new Error("Server is unreachable. Please check if the server is running.");
    }
    throw err;
  }
}

export async function fetchLibrary() {
  const res = await request("/library");
  return res.json();
}

export async function discoverServers() {
  try {
    const res = await fetch(`${BASE_URL}/discover`);
    if (!res.ok) throw new Error("Discovery request failed");
    return res.json();
  } catch (err) {
    if (err.name === "TypeError" || err.message === "Failed to fetch") {
      throw new Error("Server is unreachable. Please check if the server is running.");
    }
    throw err;
  }
}

export function streamUrl(path) {
  // Normalize backslashes to forward slashes for URLs
  const normalizedPath = path.replace(/\\/g, '/');
  return `${BASE_URL}/stream/${normalizedPath}?token=${encodeURIComponent(token)}`;
}

export async function saveProgress(path, positionSecs, durationSecs) {
  await request("/progress", {
    method: "POST",
    body: JSON.stringify({ filePath: path, positionSecs, durationSecs }),
  });
}

export async function fetchAllProgress() {
  const res = await request("/progress");
  return res.json();
}

export async function logActivity(path, event) {
  await request("/activity", {
    method: "POST",
    body: JSON.stringify({ filePath: path, event }),
  });
}

export async function fetchActivityLog() {
  const res = await request("/activity");
  return res.json();
}

export async function fetchDevices() {
  const res = await request("/devices");
  return res.json();
}

export async function approveDevice(deviceId) {
  await request("/devices/approve", {
    method: "POST",
    body: JSON.stringify({ deviceId }),
  });
}

export async function revokeDevice(deviceId) {
  await request("/devices/revoke", {
    method: "POST",
    body: JSON.stringify({ deviceId }),
  });
}
