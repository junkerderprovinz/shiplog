<?php
/* The libraries the engine's build carries, as its components command prints
   them, by name and each with its (i) from the locale files. A row without a
   version, a repository or a licence is left out, and so is an engine too old
   to know the command. */
return function ($cmd, $L) {
  $rows = json_decode((string)@shell_exec($cmd), true);
  $out = array();
  if (!is_array($rows)) return $out;
  foreach ($rows as $c) {
    if (empty($c['name']) || empty($c['version']) || empty($c['repoUrl']) || empty($c['license']) || empty($c['licenseUrl'])) continue;
    $key = 's_cc_'.strtolower($c['name']);
    $out[] = array('name' => $c['name'], 'version' => $c['version'], 'repo' => $c['repoUrl'],
                   'license' => $c['license'], 'licenseUrl' => $c['licenseUrl'], 'hint' => isset($L[$key]) ? $L[$key] : '');
  }
  usort($out, function ($a, $b) { return strcasecmp($a['name'], $b['name']); });
  return $out;
};
