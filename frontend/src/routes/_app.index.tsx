 
import { createFileRoute } from '@tanstack/react-router';
import { TonightScreen } from '@/components/tonight/TonightScreen';

export const Route = createFileRoute('/_app/')({ component: TonightScreen });
