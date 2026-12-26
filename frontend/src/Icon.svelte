<script module lang="ts">
  export type IconName = keyof typeof paths
  const paths = {
    Home: 'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
    Machines: 'M3 4h18v13H3z M8 21h8 M12 17v4',
    Network: 'M9 3h6v5H9z M2 16h6v5H2z M16 16h6v5h-6z M12 8v4 M5 16v-4h14v4',
    Assets: 'M3 7l9-5 9 5-9 5z M3 7v10l9 5 9-5V7 M12 12v10 M7.5 4.5l9 5',
    Access: 'M12 2 3.5 5.5v5c0 5.5 4 9.5 8.5 11.5 4.5-2 8.5-6 8.5-11.5v-5z M8 12l2.5 2.5L16 9',
    Host: 'M3 3h18v7H3z M3 14h18v7H3z M6 6.5h1 M6 17.5h1',
    Settings: 'M3 7h3m5 0h10M3 17h10m5 0h3 M6 7a2.5 2.5 0 1 0 5 0 2.5 2.5 0 1 0-5 0 M13 17a2.5 2.5 0 1 0 5 0 2.5 2.5 0 1 0-5 0',
    Bell: 'M5 10a7 7 0 0 1 14 0c0 4 2 5 2 7H3c0-2 2-3 2-7M10 20a2.5 2.5 0 0 0 4 0',
    Chip: 'M5 5h14v14H5z M9 9h6v6H9z M9 2v3m6-3v3M9 19v3m6-3v3M2 9h3m-3 6h3m14-6h3m-3 6h3',
    Forwards: 'M3 7h18m-4-4 4 4-4 4M21 17H3m4 4-4-4 4-4',
    Peers: 'M2 5h7v14H2z M15 5h7v14h-7z M9 12h6 M5 8.5h1 M18 8.5h1',
    Transfer: 'M8 20V4M4 8l4-4 4 4 M16 4v16M12 16l4 4 4-4',
    Upgrade: 'M12 21V8 M6 14l6-6 6 6 M4 3h16',
    Refresh: 'M21 4v6h-6 M21 10a9.25 9.25 0 0 0-16.5-3 M3 20v-6h6 M3 14a9.25 9.25 0 0 0 16.5 3',
    Sun: 'M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0 M12 1v2 M12 21v2 M1 12h2 M21 12h2 M4 4l1.5 1.5 M18.5 18.5 20 20 M4 20l1.5-1.5 M18.5 5.5 20 4',
    Moon: 'M21 14A9 9 0 0 1 10 3a9.1 9.1 0 1 0 11 11Z',
    Ascending: 'm5 15 7-7 7 7',
    Next: 'm9 6 6 6-6 6',
    Collapse: 'M3 4h18v16H3z M9 4v16 M17 9l-3 3 3 3',
    Expand: 'M3 4h18v16H3z M9 4v16 M14 9l3 3-3 3',
    CollapseRight: 'M3 4h18v16H3z M15 4v16 M7 9l3 3-3 3',
    ExpandRight: 'M3 4h18v16H3z M15 4v16 M10 9l-3 3 3 3',
    Back: 'M21 12H3M9 6l-6 6 6 6',
    Close: 'M6 6l12 12M6 18 18 6',
    Search: 'M16 16l5 5M3 10.5a7.5 7.5 0 1 0 15 0 7.5 7.5 0 1 0-15 0',
    Kernel: 'M2 7l10-5 10 5-10 5z M2 12l10 5 10-5 M2 17l10 5 10-5',
    Vaults: 'M5 10h14v11H5zM8 10V7a4 4 0 1 1 8 0v3M12 14v3',
    Disks: 'M3 14 6 4h12l3 10v6H3z M3 14h18 M6 17h1',
    Policies: 'M5 2h9l5 5v15H5z M14 2v6h5 M9 12h6M9 16h5',
    Check: 'M4 12l5 5L20 6',
    Error: 'M8 3h8l5 5v8l-5 5H8l-5-5V8zM12 8v5M12 16v.5',
    Warning: 'M12 2 2 21h20z M12 9v5 M12 17v.4',
    Add: 'M12 5v14M5 12h14',
    More: 'M11.4 4.4h1.2v1.2h-1.2z M11.4 11.4h1.2v1.2h-1.2z M11.4 18.4h1.2v1.2h-1.2z',
    Copy: 'M8 8h13v13H8z M16 8V3H3v13h5',
    Project: 'M3 5h7l2 3h9v12H3z',
    Terminal: 'M3 5l7 7-7 7 M12 19h9',
    Arrow: 'M3 12h18M15 6l6 6-6 6',
    Console: 'M3 4h18v16H3z M7 9l3 3-3 3 M13 15h4',
    Logs: 'M4 5h16 M4 10h16 M4 15h16 M4 20h9',
    Start: 'M6 4l14 8-14 8z',
    Stop: 'M5 5h14v14H5z',
    Pause: 'M6 4h4v16H6z M14 4h4v16h-4z',
    Restart: 'M20 3v6h-6 M20 9a8.5 8.5 0 1 0 .5 4.5',
    Edit: 'M4 20l1-5L16 4l4 4L9 19z M13 7l4 4',
    Save: 'M12 3v12 M7 10l5 5 5-5 M4 16v5h16v-5',
    Label: 'M3 3h9l9 9-9 9-9-9z M7.5 7v1',
    Remove: 'M4 6h16 M9 6V3h6v3 M6 6v15h12V6 M10 10v7 M14 10v7',
  }
</script>
<script lang="ts">
  let { name, size = 18 }: { name: IconName, size?: number } = $props()
</script>
<svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="square" aria-hidden="true">
  <path d={paths[name]} />
</svg>
