import { useState, useEffect, useRef } from 'react'
import { login as apiLogin, fetchLibrary, streamUrl, logout as apiLogout, getToken, discoverServers, setBaseUrl, saveProgress, fetchAllProgress, logActivity, getIsOwner, fetchDevices, approveDevice, revokeDevice } from './api'
import './App.css'

function ServerList({ onSelect }) {
  const [servers, setServers] = useState([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    async function poll() {
      try {
        const found = await discoverServers();
        if (!cancelled) {
          setServers(found);
          setLoading(false);
          setError(""); // Clear error if discovery recovers
        }
      } catch (e) {
        if (!cancelled) {
          setError("Local discovery agent is offline. You can still manually select 'This PC' if it is running.");
        }
      }
    }
    poll();
    const interval = setInterval(poll, 5000); // poll every 5s
    return () => {
      cancelled = true;
      clearInterval(interval);
    };
  }, []);

  return (
    <div className="login-container">
      <div className="login-card" style={{ maxWidth: '500px' }}>
        <div className="login-header">
          <h1>StreamNest</h1>
          <p>Select a media server to connect</p>
        </div>
        {error && <div className="error-message">{error}</div>}
        
        <div className="servers-list-container">
          <div className="server-item local" onClick={() => onSelect({ name: "This PC", addr: "localhost", port: 8080 })}>
            <span className="server-icon">🖥️</span>
            <div className="server-details">
              <span className="server-name">This PC</span>
              <span className="server-addr">localhost:8080 (Local)</span>
            </div>
          </div>
          
          {servers.map((s) => (
            <div key={s.name} className="server-item peer" onClick={() => onSelect(s)}>
              <span className="server-icon">🌐</span>
              <div className="server-details">
                <span className="server-name">{s.name}</span>
                <span className="server-addr">{s.addr}:{s.port} (LAN)</span>
              </div>
            </div>
          ))}
        </div>

        {loading && <div className="loading-servers">Searching your local network...</div>}
        
        {!loading && servers.length === 0 && (
          <p className="hint-text" style={{ fontSize: '12px', color: 'var(--text-muted)', textAlign: 'center', marginTop: '15px' }}>
            No other servers found. Make sure they are running and connected to the same Wi-Fi.
          </p>
        )}
      </div>
    </div>
  );
}

function Dashboard({ token, baseUrl }) {
  const [stats, setStats] = useState(null);
  const [devices, setDevices] = useState([]);
  const [deviceError, setDeviceError] = useState("");

  const loadDevices = async () => {
    try {
      const data = await fetchDevices();
      setDevices(data);
    } catch (err) {
      setDeviceError("Failed to load devices");
      console.error(err);
    }
  };

  useEffect(() => {
    // Replace http:// or https:// with ws:// or wss:// respectively
    const wsUrl = baseUrl.replace(/^http/, "ws") + `/ws/stats?token=${encodeURIComponent(token)}`;
    const socket = new WebSocket(wsUrl);
    socket.onmessage = (e) => {
      const msg = JSON.parse(e.data);
      if (msg.type === "stats") setStats(msg.data);
    };

    loadDevices();
    const interval = setInterval(loadDevices, 5000);

    return () => {
      socket.close();
      clearInterval(interval);
    };
  }, [baseUrl, token]);

  const handleApprove = async (id) => {
    try {
      await approveDevice(id);
      loadDevices();
    } catch (err) {
      alert("Failed to approve device");
    }
  };

  const handleRevoke = async (id) => {
    try {
      await revokeDevice(id);
      loadDevices();
    } catch (err) {
      alert("Failed to revoke device");
    }
  };

  if (!stats) {
    return (
      <div className="dashboard-container loading">
        <div className="dashboard-loading">Connecting to System Monitor...</div>
      </div>
    );
  }

  return (
    <div className="dashboard-container">
      <div className="dashboard-header">
        <h2>System Monitor</h2>
        <div className="pulse-dot-container">
          <span className="pulse-dot" />
          <span className="pulse-text">Live updates</span>
        </div>
      </div>
      <div className="dashboard-grid">
        <div className="dashboard-card">
          <span className="card-label">CPU Usage</span>
          <span className="card-value">{stats.cpuPercent.toFixed(1)}%</span>
        </div>
        <div className="dashboard-card">
          <span className="card-label">Memory Usage</span>
          <span className="card-value">{stats.ramUsedMB.toFixed(0)} / {stats.ramTotalMB.toFixed(0)} MB</span>
        </div>
        <div className="dashboard-card">
          <span className="card-label">Network Upload</span>
          <span className="card-value">↑ {(stats.netSentBps / 1024 / 1024 * 8).toFixed(1)} Mbps</span>
        </div>
        <div className="dashboard-card">
          <span className="card-label">Network Download</span>
          <span className="card-value">↓ {(stats.netRecvBps / 1024 / 1024 * 8).toFixed(1)} Mbps</span>
        </div>
        <div className="dashboard-card">
          <span className="card-label">Active Streams</span>
          <span className="card-value">{stats.activeStreams}</span>
        </div>
      </div>

      <div className="dashboard-section">
        <div className="dashboard-header">
          <h2>Device Management</h2>
        </div>
        {deviceError && <div className="error">{deviceError}</div>}
        <div className="table-responsive">
          <table className="devices-table">
            <thead>
              <tr>
                <th>Device</th>
                <th>User</th>
                <th>Status</th>
                <th>Last Active</th>
                <th>Action</th>
              </tr>
            </thead>
            <tbody>
              {devices.length === 0 ? (
                <tr>
                  <td colSpan="5" className="empty-table">No devices registered yet</td>
                </tr>
              ) : (
                devices.map((dev) => (
                  <tr key={dev.id}>
                    <td>
                      <div className="device-label-text">{dev.label || "Generic Web Client"}</div>
                      <div className="device-id-text">{dev.id}</div>
                    </td>
                    <td><strong>{dev.username}</strong></td>
                    <td>
                      <span className={`status-badge status-${dev.status}`}>
                        {dev.status}
                      </span>
                    </td>
                    <td>{new Date(dev.lastSeen).toLocaleString()}</td>
                    <td>
                      {dev.status === "trusted" ? (
                        <button className="btn-revoke" onClick={() => handleRevoke(dev.id)}>Revoke</button>
                      ) : (
                        <button className="btn-approve" onClick={() => handleApprove(dev.id)}>Approve</button>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

function FolderTree({ node, onSelectVideo, currentVideoPath, progressMap }) {
  const [isOpen, setIsOpen] = useState(true);

  if (!node) return null;

  if (node.isDir) {
    const displayName = node.path === "" ? "Shared Library" : node.name;
    return (
      <div className="folder-node">
        <div className="folder-title" onClick={() => setIsOpen(!isOpen)}>
          <span className="icon">{isOpen ? "📂" : "📁"}</span>
          <span className="name">{displayName}</span>
        </div>
        {isOpen && node.children && (
          <div className="folder-children">
            {node.children.map((child, idx) => (
              <FolderTree
                key={idx}
                node={child}
                onSelectVideo={onSelectVideo}
                currentVideoPath={currentVideoPath}
                progressMap={progressMap}
              />
            ))}
          </div>
        )}
      </div>
    );
  } else {
    const isSelected = currentVideoPath === node.path;
    const progress = progressMap ? progressMap[node.path] : null;
    const percent = progress && progress.durationSecs > 0 ? (progress.positionSecs / progress.durationSecs) * 100 : 0;

    return (
      <div
        className={`file-node ${isSelected ? "selected" : ""}`}
        onClick={() => onSelectVideo(node)}
      >
        <span className="icon">🎬</span>
        <div className="file-info-col">
          <span className="name">{node.name}</span>
          {percent > 0 && percent < 95 && (
            <div className="progress-bar-container">
              <div className="progress-bar-fill" style={{ width: `${percent}%` }} />
            </div>
          )}
        </div>
        {node.subtitles && node.subtitles.length > 0 && (
          <span className="badge" title={`${node.subtitles.length} Subtitle(s)`}>
            CC
          </span>
        )}
      </div>
    );
  }
}

function App() {
  const [selectedServer, setSelectedServer] = useState(null);
  const [token, setToken] = useState(getToken());
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [library, setLibrary] = useState(null);
  const [nowPlaying, setNowPlaying] = useState(null);
  const [loading, setLoading] = useState(false);
  const [progressMap, setProgressMap] = useState({});
  const [pendingApproval, setPendingApproval] = useState(false);

  const lastReported = useRef(0);
  const hasStartedOnce = useRef(false);

  useEffect(() => {
    if (token && selectedServer) {
      loadLibrary();
    }
  }, [token, selectedServer]);

  useEffect(() => {
    lastReported.current = 0;
    hasStartedOnce.current = false;
    if (nowPlaying) {
      logActivity(nowPlaying.path, "started").catch((err) => {
        console.error("Failed to log activity:", err);
      });
    }
  }, [nowPlaying]);

  useEffect(() => {
    if (pendingApproval) {
      const interval = setInterval(async () => {
        try {
          const data = await fetchLibrary();
          if (data) {
            setLibrary(data);
            setPendingApproval(false);
            setError("");
            await loadProgress();
          }
        } catch (err) {
          // Keep waiting if still forbidden (pending)
        }
      }, 3000);
      return () => clearInterval(interval);
    }
  }, [pendingApproval]);

  const loadProgress = async () => {
    try {
      const data = await fetchAllProgress();
      const mapping = {};
      data.forEach(p => {
        mapping[p.filePath] = p;
      });
      setProgressMap(mapping);
    } catch (err) {
      console.error("Failed to load playback progress:", err);
    }
  };

  const loadLibrary = async () => {
    setLoading(true);
    setError("");
    try {
      const data = await fetchLibrary();
      setLibrary(data);
      setPendingApproval(false);
      await loadProgress();
    } catch (err) {
      if (err.message.includes("device pending approval")) {
        setPendingApproval(true);
      } else if (err.message.includes("device access revoked")) {
        setError("This device's access has been revoked by the server owner.");
      } else {
        setError(err.message || "Failed to load library");
      }
      if (err.message.includes("Session expired")) {
        setToken(null);
      }
    } finally {
      setLoading(false);
    }
  };

  const handleLogin = async (e) => {
    e.preventDefault();
    setError("");
    try {
      const result = await apiLogin(username, password);
      if (result.deviceStatus === "pending") {
        setPendingApproval(true);
        return;
      }
      if (result.deviceStatus === "revoked") {
        setError("This device's access has been revoked by the server owner.");
        return;
      }
      setToken(result.token);
    } catch (err) {
      setError(err.message || "Login failed");
    }
  };

  const handleLogout = () => {
    apiLogout();
    setToken(null);
    setLibrary(null);
    setNowPlaying(null);
    setSelectedServer(null); // return to server selection
    setPendingApproval(false);
  };

  const handleSelectServer = (server) => {
    setBaseUrl(`http://${server.addr}:${server.port}`);
    setSelectedServer(server);
  };

  const getSubtitleUrl = (videoPath, subFile) => {
    const normPath = videoPath.replace(/\\/g, '/');
    const parts = normPath.split("/");
    parts.pop();
    if (parts.length === 0) {
      return streamUrl(subFile);
    }
    parts.push(subFile);
    return streamUrl(parts.join("/"));
  };

  const handleTimeUpdate = (e) => {
    if (!nowPlaying) return;
    const now = e.target.currentTime;
    const duration = e.target.duration;
    if (!duration || duration <= 0) return;

    if (Math.abs(now - lastReported.current) < 5) return; // throttle to 5s
    lastReported.current = now;

    saveProgress(nowPlaying.path, now, duration).then(() => {
      setProgressMap(prev => ({
        ...prev,
        [nowPlaying.path]: { filePath: nowPlaying.path, positionSecs: now, durationSecs: duration }
      }));
    }).catch((err) => {
      console.error("Failed to save progress:", err);
    });
  };

  const handleLoadedMetadata = (e) => {
    if (!nowPlaying) return;
    const saved = progressMap[nowPlaying.path];
    if (saved && saved.positionSecs > 0) {
      const threshold = saved.durationSecs * 0.95;
      if (saved.positionSecs < threshold) {
        e.target.currentTime = saved.positionSecs;
      }
    }
  };

  if (!selectedServer) {
    return <ServerList onSelect={handleSelectServer} />;
  }

  if (pendingApproval) {
    return (
      <div className="login-container">
        <div className="login-card pending-card">
          <div className="login-header">
            <span className="logo-icon loading-spin" style={{ display: 'inline-block', fontSize: '48px', animation: 'spin 4s infinite linear' }}>⏳</span>
            <h1 style={{ marginTop: '20px' }}>Waiting for Approval</h1>
            <p style={{ marginTop: '10px', color: 'var(--text-secondary)' }}>The server owner needs to approve this device before you can continue.</p>
          </div>
          <button className="login-btn" style={{ marginTop: '30px' }} onClick={handleLogout}>
            Cancel / Log Out
          </button>
        </div>
      </div>
    );
  }

  if (!token) {
    return (
      <div className="login-container">
        <div className="login-card">
          <div className="login-header">
            <h1>StreamNest</h1>
            <p>Enter credentials to access your media library</p>
          </div>
          {error && <div className="error-message">{error}</div>}
          <form className="login-form" onSubmit={handleLogin}>
            <div className="form-group">
              <label htmlFor="username">Username</label>
              <input
                id="username"
                type="text"
                placeholder="owner"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                required
              />
            </div>
            <div className="form-group">
              <label htmlFor="password">Password</label>
              <input
                id="password"
                type="password"
                placeholder="••••••••"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
              />
            </div>
            <button type="submit" className="login-btn">
              Log In
            </button>
          </form>
        </div>
      </div>
    );
  }

  return (
    <div className="app-container">
      <header>
        <h1>StreamNest</h1>
        <div className="user-info">
          <span>Logged in as <strong>owner</strong></span>
          <button className="logout-btn" onClick={handleLogout}>
            Log Out
          </button>
        </div>
      </header>

      <div className="main-content">
        <aside className="sidebar">
          <div className="sidebar-header">
            <span>Media Files</span>
            <button style={{ padding: '4px 8px', fontSize: '11px', boxShadow: 'none' }} onClick={loadLibrary}>
              🔄 Refresh
            </button>
          </div>
          <div className="library-tree">
            {loading && <div className="loading">Loading library...</div>}
            {error && <div className="error">{error}</div>}
            {!loading && library && (
              <FolderTree
                node={library}
                onSelectVideo={setNowPlaying}
                currentVideoPath={nowPlaying?.path}
                progressMap={progressMap}
              />
            )}
          </div>
        </aside>

        <main className="player-area">
          {nowPlaying ? (
            <>
              <div className="video-container">
                <video
                  key={nowPlaying.path}
                  controls
                  autoPlay
                  src={streamUrl(nowPlaying.path)}
                  onTimeUpdate={handleTimeUpdate}
                  onLoadedMetadata={handleLoadedMetadata}
                  onPause={() => {
                    if (nowPlaying) {
                      logActivity(nowPlaying.path, "paused").catch((err) => console.error("Failed to log pause:", err));
                    }
                  }}
                  onPlay={() => {
                    if (nowPlaying) {
                      if (hasStartedOnce.current) {
                        logActivity(nowPlaying.path, "resumed").catch((err) => console.error("Failed to log resume:", err));
                      } else {
                        hasStartedOnce.current = true;
                      }
                    }
                  }}
                  onEnded={() => {
                    if (nowPlaying) {
                      logActivity(nowPlaying.path, "finished").catch((err) => console.error("Failed to log finished:", err));
                    }
                  }}
                >
                  {(nowPlaying.subtitles || []).map((sub) => (
                    <track
                      key={sub}
                      kind="subtitles"
                      src={getSubtitleUrl(nowPlaying.path, sub)}
                      label={sub}
                      default={sub === (nowPlaying.subtitles || [])[0]}
                    />
                  ))}
                </video>
              </div>
              <div className="player-footer">
                <h2>{nowPlaying.name}</h2>
                <div className="path-info">Path: {nowPlaying.path}</div>
              </div>
            </>
          ) : getIsOwner() ? (
            <Dashboard token={token} baseUrl={`http://${selectedServer.addr}:${selectedServer.port}`} />
          ) : (
            <div className="no-video">
              <span className="logo-icon">📺</span>
              <h2>No Video Selected</h2>
              <p>Choose a movie or video from the sidebar library to begin streaming.</p>
            </div>
          )}
        </main>
      </div>
    </div>
  );
}

export default App
