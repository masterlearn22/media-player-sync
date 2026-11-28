import { useMemo } from 'react';
import { isCapacitorRuntime, isWailsRuntime } from '../services/api';

export type PlatformKind = 'wails' | 'capacitor' | 'web';

interface WailsAppBindings {
  SelectMediaFolder?: () => Promise<string>;
  WindowMinimize?: () => Promise<void>;
  WindowMaximize?: () => Promise<void>;
  WindowClose?: () => Promise<void>;
  ToggleFullscreen?: () => Promise<boolean>;
  SetFullscreen?: (fullscreen: boolean) => Promise<void>;
  IsFullscreen?: () => Promise<boolean>;
  GetServerInfo?: () => Promise<{ port: number; lan_ips: string[]; urls: string[]; ffmpeg_available: boolean }>;
}

declare global {
  interface Window {
    go?: {
      main?: {
        App?: WailsAppBindings;
      };
    };
  }
}

export function usePlatform() {
  return useMemo(() => {
    const wails = isWailsRuntime();
    const capacitor = isCapacitorRuntime();
    const platform: PlatformKind = wails ? 'wails' : capacitor ? 'capacitor' : 'web';

    const bindings = window.go?.main?.App;

    return {
      platform,
      isDesktop: wails,
      isMobile: capacitor,
      isWeb: !wails && !capacitor,
      hasNativeFolderPicker: Boolean(bindings?.SelectMediaFolder),
      selectMediaFolder: async (): Promise<string> => {
        if (!bindings?.SelectMediaFolder) return '';
        return bindings.SelectMediaFolder();
      },
      windowMinimize: () => bindings?.WindowMinimize?.(),
      windowMaximize: () => bindings?.WindowMaximize?.(),
      windowClose: () => bindings?.WindowClose?.(),
      toggleDesktopFullscreen: () => bindings?.ToggleFullscreen?.(),
      setDesktopFullscreen: (fullscreen: boolean) => bindings?.SetFullscreen?.(fullscreen),
      isDesktopFullscreen: () => bindings?.IsFullscreen?.(),
    };
  }, []);
}
