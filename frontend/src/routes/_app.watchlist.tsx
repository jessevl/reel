 
import { createFileRoute } from '@tanstack/react-router';
import { WatchlistScreen } from '@/components/discover/WatchlistScreen';

export const Route = createFileRoute('/_app/watchlist')({ component: WatchlistScreen });
