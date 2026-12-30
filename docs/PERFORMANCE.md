# Performance and recovery results

Measurements were taken on 28–29 December 2026 UTC on the original deployment with separate service users and external web assets. They describe one small installation with a nearly empty store. Use them for sizing a pilot and measure again with representative mailboxes.

## Host and measurement scope

- Ubuntu 24.04 LTS on KVM, Linux 6.8, x86-64, one vCPU, about 961 MiB RAM and an 8.7 GiB root filesystem.
- Go 1.27.5, Stalwart 1.4.0 with SQLite and filesystem blobs, local Unbound, LUKS2 over a preallocated ext4 image. Spam checks and TLS were enabled.
- For each of the core, web, DNS, volume, guard, renewal and challenge units, the sampler collected all current cgroup PIDs. The three daemons had one process each. The setup units had exited and the certificate timer had no active job in the idle samples.
- The sampler summed RSS, PSS, anonymous PSS and swap from `/proc/PID/smaps_rollup`. CPU is the change in the sum of cgroup v2 `cpu.stat` usage in microseconds divided by elapsed microseconds, as a percentage of one CPU. Each idle run had 13 samples, spaced five seconds apart.
- RSS counts shared pages in every process. PSS divides those pages among mappings. Cgroup `memory.current` charges pages differently, including file cache ownership. None of these measures fully allocates shared kernel work, disk encryption, systemd, the operating system or unrelated applications to JHMail. Temporary jobs such as backups and ACME renewal need additional headroom.

## Idle memory and CPU

| Final build, 60 seconds | RSS min / median / max, MiB | PSS min / median / max, MiB | Median cgroup memory, MiB | CPU |
| --- | --- | --- | ---: | ---: |
| Clean deployment after test account removal | 109.31 / 109.45 / 109.45 | 100.52 / 100.66 / 100.66 | 43.32 | 0.0038% |
| After HTTPS load and two 6 MiB downloads, 15 seconds to settle | 121.74 / 121.74 / 121.89 | 112.57 / 112.64 / 112.78 | 56.56 | 0.0116% |

At the first clean sample the mail core used 84.62 MiB RSS, Webmail 10.57 MiB and Unbound 14.11 MiB. Total median anonymous PSS was 41.00 MiB and reported swap was zero. The two CPU windows lasted 60.095 and 60.122 seconds respectively. At this scale scheduling and background traffic can substantially change a short measurement.

The final clean and post-download medians met the 128 MiB idle goal. The goal is workload-dependent. In an earlier run after a complete 6 MiB upload and local delivery, RSS settled at 133.28 MiB and PSS at 124.54 MiB for the median sample. With core allocator tuning, a later single observation after approximately 4.5 hours of runtime was 134.84 MiB RSS and 125.85 MiB PSS. The final web build additionally reuses the startup compressor and releases unused startup memory. A long-duration full-upload soak was not repeated on that exact build.

## Local HTTPS workload

The load driver ran on the target via loopback with the actual host name and certificate validation. Each worker warmed its own persistent TLS connection before the timed burst. The mailbox request used a signed-in session and a three-message inbox. All timed requests produced HTTP 200 and the expected response. CPU time includes the service cgroups only.

| Operation | Workers | Requests | Elapsed | Successful requests/s | Median | p95 | Slowest | Service CPU |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| GET homepage | 8 | 120 | 0.3296 s | 364.11 | 19.17 ms | 33.97 ms | 53.99 ms | 37.7 ms |
| POST authenticated message list | 4 | 80 | 0.3845 s | 208.05 | 17.01 ms | 31.50 ms | 36.00 ms | 130.0 ms |

These short bursts exclude Internet latency, initial TLS handshakes and interactive sign-in. Rates are sensitive to the same-host client and hypervisor scheduling. They do not establish sustained throughput or a maximum user count. The observed RSS sample peaks were 118.02 MiB for the homepage and 120.63 MiB for the list.

## Attachments

A random 6,291,456-byte attachment survived Webmail upload, authenticated submission, local delivery and streamed retrieval with a matching SHA-256 digest. The encoded message was 8,610,755 bytes. One run took 1.038 seconds, including a 0.5-second polling interval. The observed sum of process RSS reached 158.88 MiB at an 80 ms sampling interval. A second run with allocator tuning took 0.879 seconds and reached 175.48 MiB sampled RSS. True instantaneous peaks could be higher. The core can buffer MIME data during validation, signing and delivery.

Following the final upgrade and restart, two independently streamed 6 MiB copies from the sender and recipient matched in 0.222 seconds including list and open requests. That check read existing messages and excluded upload and SMTP work.

## Storage

| Resource | Observed size |
| --- | ---: |
| JHMail binaries, core, assets, licenses, units, scripts, site configuration and dedicated DNS state | 173.99 MiB allocated |
| Preallocated LUKS image on the host | 3,072 MiB |
| Files inside the volume after cleanup | 14.23 MiB |
| Space available inside the volume | 2,843.67 MiB |
| Root filesystem space available | 2,770.89 MiB |

The application footprint was measured with `du -s -B1`. Files inside the image share its allocation. The image and dedicated program files together occupied about 3.17 GiB. The installed-size metadata for the seven direct packages age, Certbot, cryptsetup, nftables, python3-acme, python3-certbot and Unbound totaled 11.68 MiB. This separate figure excludes shared dependencies and does not measure incremental installation space. The measured data volume can grow with SQLite write-ahead files, spam data, logs and queued mail.

## Service recovery

| Controlled operation | Elapsed to readiness | Observation |
| --- | ---: | --- |
| Restart DNS, mail and web together | 2.375 s | Private readiness and verified HTTPS returned success |
| SIGKILL to Webmail main process | 3.479 s | New PID and successful HTTPS response |
| SIGTERM to mail core main process | 5.681 s | New PID and ready JMAP service |

The queue was checked before the restart exercises. The five messages in the test IMAP inbox remained accessible afterward. The web test measured an abrupt exit. The core test exercised automatic restart after termination. Neither result represents a power failure, OS boot, cold LUKS unlock or crash consistency under sustained writes.

To reproduce the idle observations, enumerate the named units with `systemctl show`, read each unit's `ControlGroup` and `cgroup.procs`, sum the corresponding memory fields and sample `usage_usec` over the same window. Record any certificate jobs, active sessions, queue depth, data size and concurrent traffic. Use a separate controlled mailbox for load testing and respect rate limits.
