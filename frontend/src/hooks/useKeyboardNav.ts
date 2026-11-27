import { useEffect } from 'react';

interface KeyboardNavOptions {
  enabled: boolean;
  onOpenPalette: () => void;
  onEscape?: () => void;
}

function isTypingTarget(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false;
  const tag = el.tagName;
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable;
}

/**
 * Provides desktop keyboard-first navigation:
 * - Ctrl+K or '/' opens Command Palette
 * - Arrow keys move focus spatially across [data-nav-item] cards and buttons
 */
export function useKeyboardNav({ enabled, onOpenPalette, onEscape }: KeyboardNavOptions) {
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        onOpenPalette();
        return;
      }

      if (e.key === '/' && !isTypingTarget(e.target)) {
        e.preventDefault();
        onOpenPalette();
        return;
      }

      if (e.key === 'Escape' && onEscape) {
        onEscape();
        return;
      }

      if (!enabled || isTypingTarget(e.target)) return;

      if (!['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(e.key)) {
        return;
      }

      const items = Array.from(document.querySelectorAll<HTMLElement>('[data-nav-item]')).filter(
        (el) => el.offsetParent !== null && !el.hasAttribute('disabled'),
      );
      if (items.length === 0) return;

      const active = document.activeElement as HTMLElement | null;
      const currentIdx = active ? items.indexOf(active) : -1;

      if (currentIdx === -1) {
        e.preventDefault();
        items[0].focus();
        items[0].scrollIntoView({ block: 'nearest', inline: 'nearest' });
        return;
      }

      e.preventDefault();
      const currentRect = items[currentIdx].getBoundingClientRect();
      const cx = currentRect.left + currentRect.width / 2;
      const cy = currentRect.top + currentRect.height / 2;

      let bestEl: HTMLElement | null = null;
      let bestScore = Number.POSITIVE_INFINITY;

      for (let i = 0; i < items.length; i++) {
        if (i === currentIdx) continue;
        const rect = items[i].getBoundingClientRect();
        const tx = rect.left + rect.width / 2;
        const ty = rect.top + rect.height / 2;
        const dx = tx - cx;
        const dy = ty - cy;

        let valid = false;
        let primary = 0;
        let secondary = 0;

        switch (e.key) {
          case 'ArrowRight':
            valid = dx > 12 && Math.abs(dy) < Math.max(currentRect.height, rect.height) * 0.85;
            primary = dx;
            secondary = Math.abs(dy) * 3;
            break;
          case 'ArrowLeft':
            valid = dx < -12 && Math.abs(dy) < Math.max(currentRect.height, rect.height) * 0.85;
            primary = -dx;
            secondary = Math.abs(dy) * 3;
            break;
          case 'ArrowDown':
            valid = dy > 12;
            primary = dy;
            secondary = Math.abs(dx) * 1.4;
            break;
          case 'ArrowUp':
            valid = dy < -12;
            primary = -dy;
            secondary = Math.abs(dx) * 1.4;
            break;
        }

        if (!valid) continue;
        const score = primary + secondary;
        if (score < bestScore) {
          bestScore = score;
          bestEl = items[i];
        }
      }

      if (bestEl) {
        bestEl.focus();
        bestEl.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      }
    };

    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [enabled, onOpenPalette, onEscape]);
}
