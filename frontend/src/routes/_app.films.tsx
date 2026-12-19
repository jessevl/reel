 
import { createFileRoute } from '@tanstack/react-router';
import { FilmsScreen } from '@/components/library/FilmsScreen';

export const Route = createFileRoute('/_app/films')({ component: FilmsScreen });
