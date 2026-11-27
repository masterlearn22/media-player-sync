import { ChevronLeft, ChevronRight } from 'lucide-react';
import { useRef, type ReactNode } from 'react';

interface CollectionRowProps {
  title: string;
  subtitle?: string;
  action?: ReactNode;
  children: ReactNode;
}

export function CollectionRow({ title, subtitle, action, children }: CollectionRowProps) {
  const scrollerRef = useRef<HTMLDivElement | null>(null);

  const scrollBy = (delta: number) => {
    scrollerRef.current?.scrollBy({ left: delta, behavior: 'smooth' });
  };

  return (
    <section className="space-y-3">
      <div className="flex items-end justify-between gap-4">
        <div>
          <h2 className="text-base font-semibold tracking-tight text-[#F5F5F3]">{title}</h2>
          {subtitle && <p className="text-xs text-[#9E9E98] mt-0.5">{subtitle}</p>}
        </div>
        <div className="flex items-center gap-2">
          {action}
          <div className="hidden sm:flex items-center gap-1">
            <button
              type="button"
              onClick={() => scrollBy(-420)}
              aria-label={`Scroll ${title} left`}
              className="flex h-7 w-7 items-center justify-center rounded border border-[#2A2A27] bg-[#1A1A18] text-[#9E9E98] hover:bg-[#242421] hover:text-[#F5F5F3]"
            >
              <ChevronLeft className="h-4 w-4" />
            </button>
            <button
              type="button"
              onClick={() => scrollBy(420)}
              aria-label={`Scroll ${title} right`}
              className="flex h-7 w-7 items-center justify-center rounded border border-[#2A2A27] bg-[#1A1A18] text-[#9E9E98] hover:bg-[#242421] hover:text-[#F5F5F3]"
            >
              <ChevronRight className="h-4 w-4" />
            </button>
          </div>
        </div>
      </div>

      <div
        ref={scrollerRef}
        className="flex gap-3.5 overflow-x-auto pb-2 scroll-smooth"
      >
        {children}
      </div>
    </section>
  );
}
