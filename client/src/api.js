let BASE_URL = "http://localhost:8080";

export function setBaseUrl(url) {
  BASE_URL = url;
}

let token = localStorage.getItem("streamnest_token") || null;

export function setToken(t) {
  token = t;
  localStorage.setItem("streamnest_token", t);
}

export function getToken() {
  return token;
}

export function logout() {
  token = null;
  localStorage.removeItem("streamnest_token");
}

async function request(path, options = {}) {
  const headers = {
    ...(options.headers || {}),
  };
  if (token) headers["Authorization"] = `Bearer ${token}`;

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
}

export async function login(username, password) {
  const res = await fetch(`${BASE_URL}/login`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json"
    },
    body: JSON.stringify({ Username: username, Password: password }),
  });
  if (!res.ok) throw new Error("Invalid username or password");
  const data = await res.json();
  setToken(data.token);
  return data.token;
}

export async function fetchLibrary() {
  const res = await request("/library");
  return res.json();
}

export async function discoverServers() {
  const res = await fetch(`${BASE_URL}/discover`);
  if (!res.ok) throw new Error("Discovery request failed");
  return res.json();
}

export function streamUrl(path) {
  // Normalize backslashes to forward slashes for URLs
  const normalizedPath = path.replace(/\\/g, '/');
  return `${BASE_URL}/stream/${normalizedPath}?token=${encodeURIComponent(token)}`;
}
