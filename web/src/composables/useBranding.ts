import { computed, onMounted, ref } from 'vue';
import { BrandingApi, type BrandingConfig } from '@/api/branding';

export function useBranding() {
  const branding = ref<BrandingConfig | null>(null);
  const brandName = computed(() => branding.value?.name?.trim() || 'filex');
  const brandLogo = computed(() => branding.value?.logo_url?.trim() || '');

  onMounted(async () => {
    try {
      branding.value = await BrandingApi.get();
    } catch {
      // Appearance is optional; keep file navigation available with defaults.
      branding.value = null;
    }
  });

  return { brandName, brandLogo };
}
