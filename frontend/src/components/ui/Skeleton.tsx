/**
 * @file Skeleton.tsx
 * @description Quiet shapes of what is loading, sized like the real thing so nothing jumps when it arrives: shelves of
 * posters, a poster grid, list rows, with a soft shimmer.
 * Used by: ui/Empty (Loading).
 */
export type SkeletonShape = 'shelves' | 'grid' | 'rows';

const Poster = () => (
  <div className="reel-sk-poster">
    <i className="reel-sk pic" />
    <i className="reel-sk line" />
    <i className="reel-sk line short" />
  </div>
);

export function Skeleton({ shape }: { shape: SkeletonShape }) {
  if (shape === 'rows') {
    return (
      <div className="reel-sk-rows" aria-hidden="true">
        {[0, 1, 2, 3, 4].map((i) => (
          <div key={i} className="reel-sk-row">
            <i className="reel-sk thumb" />
            <span>
              <i className="reel-sk line" />
              <i className="reel-sk line short" />
            </span>
          </div>
        ))}
      </div>
    );
  }
  if (shape === 'grid') {
    return (
      <div className="reel-grid" aria-hidden="true">
        {Array.from({ length: 12 }, (_, i) => (
          <Poster key={i} />
        ))}
      </div>
    );
  }
  return (
    <div className="reel-sk-shelves" aria-hidden="true">
      {[0, 1].map((r) => (
        <div key={r}>
          <i className="reel-sk head" />
          <div className="reel-sk-shelf">
            {Array.from({ length: 8 }, (_, i) => (
              <Poster key={i} />
            ))}
          </div>
        </div>
      ))}
    </div>
  );
}
