 
import { createFileRoute } from '@tanstack/react-router';
import { DiscoverScreen } from '@/components/discover/DiscoverScreen';

export const Route = createFileRoute('/_app/discover')({ component: DiscoverScreen });
