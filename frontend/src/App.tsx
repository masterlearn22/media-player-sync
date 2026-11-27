import { Film, Home as HomeIcon, Library as LibraryIcon, Radio, Search, Settings as SettingsIcon } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';
import { CommandPalette } from './components/CommandPalette';
import { useKeyboardNav } from './hooks/useKeyboardNav';
import { usePlatform } from './hooks/usePlatform';
import { CollectionDetail } from './pages/CollectionDetail';
import { Home } from './pages/Home';
import { Library } from './pages/Library';
import { Player } from './pages/Player';
import { ServerConnect } from './pages/ServerConnect';
import { Settings } from './pages/Settings';
import { api, getStoredServerUrl } from './services/api';
import type { AppRoute } from './types/media';

export function App() {
  const { isMobile } = usePlatform();
  const [route, setRoute] = useState<AppRoute>(() => {
    if (isMobile && !getStoredServerUrl()) {
      return { page: 'connect' };
    }
    return { page: 'home' };
  });
  const [, setHistory] = useState<AppRoute[]>([]);
  const [paletteOpen, setPaletteOpen] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);

  const navigate = useCallback((next: AppRoute) => {
    setRoute((prev) => {
      if (prev.page !== 'player') {
        setHistory((h) => [...h.slice(-10), prev]);
      }
      return next;
    });
  }, []);

  const goBack = useCallback(() => {
    setHistory((h) => {
      if (h.length === 0) {
        setRoute({ page: 'home' });
        return h;
      }
      const prev = h[h.length - 1];
      setRoute(prev);
      return h.slice(0, -1);
    });
  }, []);

  // Open file passed via Windows "Open with" (cold start binding + second-instance event).
  useEffect(() => {
    let cancelled = false;

    const handleOpenFilePath = async (filePath: string) => {
      if (!filePath || cancelled) return;
      try {
        const result = await api.openFile(filePath);
        if (!cancelled) {
          navigate({ page: 'player', mediaId: result.media_id });
        }
      } catch (e) {
        console.error('open-file error:', e);
      }
    };

    const wailsApp = (window as unknown as {
      go?: { main?: { App?: { GetPendingOpenFile?: () => Promise<string> } } };
      runtime?: { EventsOn?: (event: string, cb: (...args: unknown[]) => void) => () => void };
    });

    if (wailsApp.go?.main?.App?.GetPendingOpenFile) {
      wailsApp.go.main.App.GetPendingOpenFile()
        .then((pending) => {
          if (pending) void handleOpenFilePath(pending);
        })
        .catch(() => {});
    }

    const unlisten = wailsApp.runtime?.EventsOn?.('open-file', (...args: unknown[]) => {
      const filePath = args[0] as string;
      if (filePath) void handleOpenFilePath(filePath);
    });

    return () => {
      cancelled = true;
      if (typeof unlisten === 'function') unlisten();
    };
  }, [navigate]);

  const openPalette = useCallback(() => setPaletteOpen(true), []);
  const closePalette = useCallback(() => setPaletteOpen(false), []);

  useKeyboardNav({
    enabled: route.page !== 'player' && !paletteOpen,
    onOpenPalette: openPalette,
    onEscape: paletteOpen ? closePalette : undefined,
  });

  if (route.page === 'player') {
    return (
      <Player
        mediaId={route.mediaId}
        startAt={route.startAt}
        localFile={route.localFile}
        onExit={goBack}
        onNavigate={navigate}
      />
    );
  }

  const navItems: Array<{ id: AppRoute['page']; label: string; icon: typeof HomeIcon; route: AppRoute }> = [
    { id: 'home', label: 'Home', icon: HomeIcon, route: { page: 'home' } },
    { id: 'library', label: 'Library', icon: LibraryIcon, route: { page: 'library' } },
    { id: 'connect', label: 'Connect', icon: Radio, route: { page: 'connect' } },
    { id: 'settings', label: 'Settings', icon: SettingsIcon, route: { page: 'settings' } },
  ];

  return (
    <div className="min-h-screen bg-[#111110] text-[#F5F5F3] flex flex-col">
      {/* Top Minimalist Cinema Bar */}
      <header className="sticky top-0 z-30 border-b border-[#2A2A27] bg-[#111110]">
        <div className="mx-auto flex h-14 max-w-7xl items-center justify-between gap-4 px-4 sm:px-6">
          <div className="flex items-center gap-6">
            <button
              type="button"
              onClick={() => navigate({ page: 'home' })}
              className="flex items-center gap-2 text-left"
            >
              <span className="flex h-7 w-7 items-center justify-center rounded border border-[#2A2A27] bg-[#1A1A18] text-[#C5A46D]">
                <Film className="h-4 w-4" strokeWidth={1.75} />
              </span>
              <span className="text-sm font-semibold tracking-wide text-[#F5F5F3]">CINEVAULT</span>
            </button>

            <nav className="hidden md:flex items-center gap-1">
              {navItems.map((item) => {
                const Icon = item.icon;
                const active = route.page === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    data-nav-item="true"
                    onClick={() => navigate(item.route)}
                    className={`flex items-center gap-1.5 rounded px-3 py-1.5 text-xs font-medium transition-colors ${
                      active
                        ? 'bg-[#242421] text-[#C5A46D] border border-[#2A2A27]'
                        : 'text-[#9E9E98] hover:text-[#F5F5F3] hover:bg-[#1A1A18] border border-transparent'
                    }`}
                  >
                    <Icon className="h-3.5 w-3.5" strokeWidth={1.5} />
                    <span>{item.label}</span>
                  </button>
                );
              })}
            </nav>
          </div>

          <button
            type="button"
            data-nav-item="true"
            onClick={openPalette}
            className="flex items-center gap-2.5 rounded border border-[#2A2A27] bg-[#1A1A18] px-3 py-1.5 text-xs text-[#9E9E98] hover:bg-[#242421] hover:text-[#F5F5F3]"
          >
            <Search className="h-3.5 w-3.5 text-[#C5A46D]" />
            <span className="hidden sm:inline">Search movies, episodes...</span>
            <span className="sm:hidden">Search</span>
            <kbd className="hidden sm:inline rounded border border-[#2A2A27] bg-[#111110] px-1.5 py-0.5 text-[10px] font-mono text-[#9E9E98]">
              Ctrl K
            </kbd>
          </button>
        </div>
      </header>

      {/* Main Content */}
      <main className="mx-auto w-full max-w-7xl flex-1 px-4 sm:px-6 py-6 pb-20 md:pb-8">
        {route.page === 'home' && <Home key={refreshKey} onNavigate={navigate} />}
        {route.page === 'library' && <Library key={refreshKey} onNavigate={navigate} />}
        {route.page === 'collection' && (
          <CollectionDetail collectionId={route.id} onNavigate={navigate} />
        )}
        {route.page === 'settings' && <Settings />}
        {route.page === 'connect' && (
          <ServerConnect
            onNavigate={navigate}
            onServerChanged={() => setRefreshKey((k) => k + 1)}
          />
        )}
      </main>

      {/* Mobile Bottom Nav */}
      <nav className="fixed bottom-0 inset-x-0 z-30 flex md:hidden border-t border-[#2A2A27] bg-[#1A1A18]">
        {navItems.map((item) => {
          const Icon = item.icon;
          const active = route.page === item.id;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => navigate(item.route)}
              className={`flex flex-1 flex-col items-center justify-center gap-1 py-2.5 text-[11px] ${
                active ? 'text-[#C5A46D]' : 'text-[#9E9E98]'
              }`}
            >
              <Icon className="h-4 w-4" strokeWidth={1.6} />
              <span>{item.label}</span>
            </button>
          );
        })}
      </nav>

      <CommandPalette
        open={paletteOpen}
        onClose={closePalette}
        onNavigate={navigate}
      />
    </div>
  );
}

export default App;
