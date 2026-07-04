import { useState, useEffect } from 'react'
import { login as apiLogin, fetchLibrary, streamUrl, logout as apiLogout, getToken, discoverServers, setBaseUrl } from './api'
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
        }
      } catch (e) {
        if (!cancelled) {
          setError("Failed to fetch peers");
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

function FolderTree({ node, onSelectVideo, currentVideoPath }) {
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
              />
            ))}
          </div>
        )}
      </div>
    );
  } else {
    const isSelected = currentVideoPath === node.path;
    return (
      <div
        className={`file-node ${isSelected ? "selected" : ""}`}
        onClick={() => onSelectVideo(node)}
      >
        <span className="icon">🎬</span>
        <span className="name">{node.name}</span>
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

  useEffect(() => {
    if (token && selectedServer) {
      loadLibrary();
    }
  }, [token, selectedServer]);

  const loadLibrary = async () => {
    setLoading(true);
    setError("");
    try {
      const data = await fetchLibrary();
      setLibrary(data);
    } catch (err) {
      setError(err.message || "Failed to load library");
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
      const t = await apiLogin(username, password);
      setToken(t);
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

  if (!selectedServer) {
    return <ServerList onSelect={handleSelectServer} />;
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
