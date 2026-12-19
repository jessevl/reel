 
import { createFileRoute } from '@tanstack/react-router';
import { SeriesScreen } from '@/components/library/SeriesScreen';

export const Route = createFileRoute('/_app/series')({ component: SeriesScreen });
