#!/usr/bin/env ruby
# Idempotently configures Runner (VpnChannelPlugin + entitlements) and
# PacketTunnelExtension (linked against Frameworks/Libbox.xcframework) in Runner.xcodeproj.
require 'xcodeproj'

project_path = File.expand_path('../Runner.xcodeproj', __dir__)
project = Xcodeproj::Project.open(project_path)

APP_BUNDLE_ID = 'com.hfdq.swiftbird'
EXT_BUNDLE_ID = 'com.hfdq.swiftbird.PacketTunnelExtension'
EXT_NAME = 'PacketTunnelExtension'
DEPLOYMENT_TARGET = '15.0'

runner = project.targets.find { |t| t.name == 'Runner' }
raise 'Runner target not found' unless runner

# 1. Ensure VpnChannelPlugin.swift is part of Runner target
runner_group = project.main_group.find_subpath('Runner', true)
vpn_plugin_ref = runner_group.files.find { |f| f.path == 'VpnChannelPlugin.swift' } ||
                 runner_group.new_file('VpnChannelPlugin.swift')
unless runner.source_build_phase.files_references.include?(vpn_plugin_ref)
  runner.source_build_phase.add_file_reference(vpn_plugin_ref)
end

# 2. Ensure Runner.entitlements is referenced and assigned
ent_ref = runner_group.files.find { |f| f.path == 'Runner.entitlements' } ||
          runner_group.new_file('Runner.entitlements')

runner.build_configurations.each do |cfg|
  cfg.build_settings['PRODUCT_BUNDLE_IDENTIFIER'] = APP_BUNDLE_ID
  cfg.build_settings['IPHONEOS_DEPLOYMENT_TARGET'] = DEPLOYMENT_TARGET
  cfg.build_settings['CODE_SIGN_ENTITLEMENTS'] = 'Runner/Runner.entitlements'
  if ENV['IOS_MANUAL_SIGN'] == '1'
    cfg.build_settings['CODE_SIGN_STYLE'] = 'Manual'
    cfg.build_settings['DEVELOPMENT_TEAM'] = ENV['APPLE_TEAM_ID'] if ENV['APPLE_TEAM_ID']
    cfg.build_settings['CODE_SIGN_IDENTITY'] = 'Apple Distribution'
    cfg.build_settings['CODE_SIGN_IDENTITY[sdk=iphoneos*]'] = 'Apple Distribution'
    cfg.build_settings['PROVISIONING_PROFILE_SPECIFIER'] = ENV['IOS_PROVISION_PROFILE_NAME'] if ENV['IOS_PROVISION_PROFILE_NAME']
  end
end

# 3. Create or fetch PacketTunnelExtension target
ext = project.targets.find { |t| t.name == EXT_NAME }
unless ext
  ext = project.new_target(:app_extension, EXT_NAME, :ios, DEPLOYMENT_TARGET)
end

ext_group = project.main_group.find_subpath(EXT_NAME, true)
ext_group.set_source_tree('<group>')
ext_group.set_path(EXT_NAME)

provider_ref = ext_group.files.find { |f| f.path == 'PacketTunnelProvider.swift' } ||
               ext_group.new_file('PacketTunnelProvider.swift')
plist_ref = ext_group.files.find { |f| f.path == 'Info.plist' } ||
            ext_group.new_file('Info.plist')
ext_ent_ref = ext_group.files.find { |f| f.path == 'PacketTunnelExtension.entitlements' } ||
              ext_group.new_file('PacketTunnelExtension.entitlements')

unless ext.source_build_phase.files_references.include?(provider_ref)
  ext.source_build_phase.add_file_reference(provider_ref)
end

ext.build_configurations.each do |cfg|
  cfg.build_settings['PRODUCT_BUNDLE_IDENTIFIER'] = EXT_BUNDLE_ID
  cfg.build_settings['PRODUCT_NAME'] = '$(TARGET_NAME)'
  cfg.build_settings['INFOPLIST_FILE'] = "#{EXT_NAME}/Info.plist"
  cfg.build_settings['CODE_SIGN_ENTITLEMENTS'] = "#{EXT_NAME}/PacketTunnelExtension.entitlements"
  cfg.build_settings['IPHONEOS_DEPLOYMENT_TARGET'] = DEPLOYMENT_TARGET
  cfg.build_settings['CURRENT_PROJECT_VERSION'] = '$(FLUTTER_BUILD_NUMBER)'
  cfg.build_settings['MARKETING_VERSION'] = '$(FLUTTER_BUILD_NAME)'
  cfg.build_settings['SWIFT_VERSION'] = '5.0'
  cfg.build_settings['TARGETED_DEVICE_FAMILY'] = '1,2'
  cfg.build_settings['SKIP_INSTALL'] = 'YES'
  cfg.build_settings['APPLICATION_EXTENSION_API_ONLY'] = 'YES'
  cfg.build_settings['LD_RUNPATH_SEARCH_PATHS'] = [
    '$(inherited)',
    '@executable_path/Frameworks',
    '@executable_path/../../Frameworks',
  ]
  cfg.build_settings['ENABLE_BITCODE'] = 'NO'
  cfg.build_settings['GENERATE_INFOPLIST_FILE'] = 'NO'
  cfg.build_settings['OTHER_LDFLAGS'] = [
    '$(inherited)',
    '-lresolv',
    '-framework',
    'UIKit',
  ]
  if ENV['IOS_MANUAL_SIGN'] == '1'
    cfg.build_settings['CODE_SIGN_STYLE'] = 'Manual'
    cfg.build_settings['DEVELOPMENT_TEAM'] = ENV['APPLE_TEAM_ID'] if ENV['APPLE_TEAM_ID']
    cfg.build_settings['CODE_SIGN_IDENTITY'] = 'Apple Distribution'
    cfg.build_settings['CODE_SIGN_IDENTITY[sdk=iphoneos*]'] = 'Apple Distribution'
    cfg.build_settings['PROVISIONING_PROFILE_SPECIFIER'] = ENV['IOS_EXT_PROVISION_PROFILE_NAME'] if ENV['IOS_EXT_PROVISION_PROFILE_NAME']
  end
end

# 4. Link Libbox.xcframework if present on disk (built in CI or locally via build-apple.sh)
libbox_path = File.expand_path('../Frameworks/Libbox.xcframework', __dir__)
if Dir.exist?(libbox_path)
  fw_group = project.main_group.find_subpath('Frameworks', true)
  libbox_ref = fw_group.files.find { |f| f.path == 'Frameworks/Libbox.xcframework' || f.path == 'Libbox.xcframework' } ||
               fw_group.new_file('Frameworks/Libbox.xcframework')
  unless ext.frameworks_build_phase.files_references.include?(libbox_ref)
    ext.frameworks_build_phase.add_file_reference(libbox_ref)
  end
  # Embed Libbox.xcframework inside Runner.app/Frameworks so the extension can load it if dynamic
  embed_fw = runner.copy_files_build_phases.find { |p| p.name == 'Embed Frameworks' }
  if embed_fw && !embed_fw.files_references.include?(libbox_ref)
    bf = embed_fw.add_file_reference(libbox_ref)
    bf.settings = { 'ATTRIBUTES' => ['CodeSignOnCopy', 'RemoveHeadersOnCopy'] }
  end
  puts "Linked Libbox.xcframework into #{EXT_NAME}"
else
  puts "WARN: #{libbox_path} not found; run core/libbox-bridge/scripts/build-apple.sh first"
end

# 5. Add dependency & Embed Foundation Extensions build phase in Runner
unless runner.dependencies.any? { |d| d.target == ext }
  runner.add_dependency(ext)
end
embed_ext = runner.copy_files_build_phases.find { |p| p.name == 'Embed Foundation Extensions' }
unless embed_ext
  embed_ext = runner.new_copy_files_build_phase('Embed Foundation Extensions')
  embed_ext.symbol_dst_subfolder_spec = :plug_ins
end
unless embed_ext.files_references.include?(ext.product_reference)
  bf = embed_ext.add_file_reference(ext.product_reference)
  bf.settings = { 'ATTRIBUTES' => ['RemoveHeadersOnCopy'] }
end

# Move 'Embed Foundation Extensions' before Flutter's 'Thin Binary' script phase
# to prevent Xcode build cycle ("Cycle inside Runner").
thin_idx = runner.build_phases.index { |p| p.respond_to?(:name) && p.name == 'Thin Binary' }
ext_idx = runner.build_phases.index(embed_ext)
if thin_idx && ext_idx && ext_idx > thin_idx
  runner.build_phases.delete_at(ext_idx)
  runner.build_phases.insert(thin_idx, embed_ext)
end

project.save
puts "Successfully configured #{APP_BUNDLE_ID} + #{EXT_BUNDLE_ID}"
