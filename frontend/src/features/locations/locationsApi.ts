import { api } from '@/services/api';

export const campus = 'donghoa';

export type CampusLocation = {
  id: number;
  name: string;
};

export const locationsApi = api.injectEndpoints({
  endpoints: (build) => ({
    getLocations: build.query<{ items: CampusLocation[] }, void>({
      query: () => ({ url: 'locations', params: { campus } }),
    }),
  }),
});
