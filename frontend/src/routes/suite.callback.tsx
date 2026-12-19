/**
 * @file suite.callback.tsx
 * @description The `/suite/callback` route: where Yard returns the browser after "Continue with Yard". Public: it works without a session.
 */
import { createFileRoute } from '@tanstack/react-router';
import { YardCallback } from '@/components/auth/YardCallback';

export const Route = createFileRoute('/suite/callback')({ component: YardCallback });
