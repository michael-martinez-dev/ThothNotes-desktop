<script lang="ts">
    const paths = {
        notes: 'M5 3h15v18H5zM9 8h7M9 12h7M9 16h4M3 7h4M3 12h4M3 17h4',
        star: 'M12 2l3 6.5 7 1-5 5 1.2 7-6.2-3.3-6.2 3.3 1.2-7-5-5 7-1Z',
        plus: 'M12 5v14M5 12h14',
        close: 'M6 6l12 12M18 6 6 18',
        back: 'M20 12H4m7-7-7 7 7 7',
        edit: 'M15 5l4 4M4 20l5-1L21 7a2.8 2.8 0 0 0-4-4L5 15Z',
        history: 'M3 12a9 9 0 1 0 3-6.7L3 8m0-5v5h5M12 7v5l3 2'
    };
    let { name, filled = false, size = 22 }: { name: keyof typeof paths, filled?: boolean, size?: number } = $props();
</script>
<svg aria-hidden="true" width={size} height={size} viewBox="0 0 24 24" stroke="currentColor"
    fill={filled ? 'currentColor' : 'none'} stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8">
    <path d={paths[name]} />
</svg>
