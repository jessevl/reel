/**
 * @file hls-light.d.ts
 * @description Types for `hls.js/light`, the build without subtitles, alternate audio and DRM (Reel's HLS has none of
 * them, and it is a third smaller). The package ships types only for its full build; the light build has the same API.
 * Used by: caps.ts and engine.ts (dynamic imports of hls.js/light).
 */
declare module 'hls.js/light' {
  import Hls from 'hls.js';
  export default Hls;
  export * from 'hls.js';
}
