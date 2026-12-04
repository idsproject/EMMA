// app/assets/builds/javascripts-shared-assets.js
// app/assets/javascripts/shared/assets.js.erb
//
// This file holds all of the constants that rely on ERB processing, which
// allows shared settings to be maintained in the Rails application.
//
// The "emma:assets:erb" Rake task processes this file through ERB in order to
// provide current values from the Ruby-on-Rails source code, except for
// Image_placeholder_asset, which is set through a `<script>` tag inserted
// earlier in the `<head>` element.
//
// @see file:lib/tasks/emma_assets.rake
// @see HeadHelper::Scripts#page_script_settings
//
// noinspection JSFileReferences, ES6UnusedImports, LongLine, LocalVariableNamingConventionJS


import { AppDebug }   from "../javascripts/application/debug";
import { deepFreeze } from "../javascripts/shared/objects";
import {
    decodeArray   as a$,
    decodeBoolean as b$,
    decodeObject  as o$,
} from "../javascripts/shared/decode";


AppDebug.file("shared/assets.js.erb");

// ============================================================================
// Type definitions
// ============================================================================

/**
 * @typedef {Object.<string,string>} StringTable
 */

/**
 * @typedef {object} ElementProperties
 *
 * @property {string|null}      [tag]
 * @property {string|null}      [type]
 * @property {string|null}      [class]
 * @property {string|null}      [icon]
 * @property {string|null}      [label]
 * @property {string|null}      [text]
 * @property {string|null}      [html]
 * @property {string|null}      [tooltip]
 * @property {function|null}    [func]
 * @property {boolean|null}     [enabled]
 */

/**
 * @typedef {ElementProperties} ToggleProperties
 *
 * @property {ElementProperties} opener
 *
 *  Label/tooltip for a button to open a collapsed element. <p/>
 *
 * @property {ElementProperties} closer
 *
 *  Label/tooltip for a button to close an expanded element. <p/>
 */

/**
 * @typedef {ElementProperties} ActionProperties
 *
 * @property {ElementProperties|null} [if_enabled]
 *
 *  Property values that apply only if the action is enabled. <p/>
 *
 * @property {ElementProperties|null} [if_disabled]
 *
 *  Property values that apply only if the action is disabled. <p/>
 */

/**
 * @typedef {Object.<string,ActionProperties>} ActionPropertiesTable
 */

/**
 * @typedef {object} EndpointProperties
 *
 * @property {ActionProperties} submit
 * @property {ActionProperties} cancel
 * @property {ActionProperties} [select]
 * @property {ActionProperties} [import]
 * @property {ActionProperties} [export]
 * @property {ActionProperties} [start]
 * @property {ActionProperties} [stop]
 * @property {ActionProperties} [pause]
 * @property {ActionProperties} [resume]
 */

/**
 * Form action label/tooltips for controller actions.
 *
 * @typedef {object} ControllerActionProperties
 *
 * @property {EndpointProperties} new
 * @property {EndpointProperties} edit
 * @property {EndpointProperties} delete
 * @property {EndpointProperties} [bulk_new]
 * @property {EndpointProperties} [bulk_edit]
 * @property {EndpointProperties} [bulk_delete]
 * @property {EndpointProperties} [remit]
 */

/**
 * @typedef {object} FieldGroupProperties
 *
 * @property {string|null}          [label]
 * @property {string|null}          [tooltip]
 * @property {boolean|string|null}  [enabled]
 * @property {boolean|string|null}  [default]
 */

/**
 * Form action label/tooltips for form field filter selections.
 *
 * @typedef {object} FilterProperties
 *
 * @property {FieldGroupProperties} available
 * @property {FieldGroupProperties} filled
 * @property {FieldGroupProperties} invalid
 * @property {FieldGroupProperties} all
 */

/**
 * Status marker label/tooltips.
 *
 * @typedef {object} StatusProperties
 *
 * @property {ElementProperties} required
 * @property {ElementProperties} invalid
 * @property {ElementProperties} valid
 * @property {ElementProperties} disabled
 * @property {ElementProperties} blank
 */

/**
 * @typedef {object} MimeProperties
 *
 * @property {Object.<string,string[]>} to_fmt
 *
 *  A table mapping MIME type to file format. <p/>
 */

/**
 * @typedef {object} FieldProperties
 *
 * @property {string} empty
 *
 *  Blank field value indicator when rendering. <p/>
 *
 * @property {string} deleted
 *
 *  A field value indicating that the field should be cleared/removed from the
 *  associated record. <p/>
 */

/**
 * @typedef {object} RepositoryProperties
 *
 * @property {StringTable} name
 *
 *  A mapping of repository name to displayable label. <p/>
 *
 * @property {string} default
 *
 *  The name of the default repository. <p/>
 *
 * @property {string[]} partner
 *
 *  The repositories that require the "partner repository workflow". <p/>
 */

/**
 * @typedef {object} UploaderProperties
 *
 * @property {string} drag_target
 *
 *  CSS class for an Uppy drag-and-drop target. <p/>
 *
 * @property {string} preview
 *
 *  CSS class for an Uppy preview thumbnail image. <p/>
 */

/**
 * @typedef {object} StyleControlProperties
 *
 * @property {string|null}          [field]
 * @property {string|null}          [label]
 * @property {string|null}          [class]
 * @property {string|null}          [tooltip]
 * @property {function|null}        [func]
 * @property {boolean|string|null}  [enabled]
 *
 * @see "en.emma.search.styles"
 */

/**
 * @typedef {object} AssetProperties
 *
 * @property {string} alt           Image alt text.
 * @property {string} class         Image CSS class.
 * @property {string} asset         Asset path to the image file.
 */

/**
 * @typedef {object} ImageProperties
 *
 * @property {AssetProperties} placeholder
 */

/**
 * Properties for a collapsible panel and its opener/closer control.
 *
 * @typedef {ToggleProperties} PanelProperties
 */

/**
 * Properties for a collapsible tree and its opener/closer control.
 *
 * @typedef {ToggleProperties} TreeProperties
 */

/**
 * @typedef {object} GridHeaderProperties
 *
 * @property {ToggleProperties} column
 * @property {ToggleProperties} row
 */

/**
 * @typedef {object} GridProperties
 *
 * @property {GridHeaderProperties}  Headers
 * @property {ActionPropertiesTable} Icons
 */

/**
 * @typedef {object} PopupProperties
 *
 * @property {ElementProperties} button
 *
 *  Popup activators. <p/>
 *
 * @property {ElementProperties} panel
 *
 *  Popup panel. <p/>
 *
 * @property {ElementProperties} closer
 *
 *  Popup panel closer control. <p/>
 *
 * @property {ElementProperties} controls
 *
 *  Popup controls below the panel. <p/>
 *
 * @property {ElementProperties} deferred
 *
 *  deferred.class: CSS class signifying deferred content. <p/>
 *
 * @property {ElementProperties} hidden
 *
 *  hidden.class: CSS class indicating a hidden element. <p/>
 */

/**
 * @typedef {object} ScrollProperties
 *
 * @property {ElementProperties} target
 *
 *  Properties for an element which is scrolled to the top. <p/>
 *
 * @property {ElementProperties} button
 *
 *  Properties for the scroll-to-top button. <p/>
 *
 * @property {ElementProperties} down
 *
 *  Properties for the scroll-down-to-top variant. <p/>
 */

/**
 * Label/tooltip/placeholder for each search type.
 *
 * @typedef {Object.<string,ElementProperties>} SearchPropertiesType
 */

/**
 * Button to expand/contract search filters.
 *
 * @typedef {object} SearchPropertiesFilter
 *
 * @property {ToggleProperties} control
 */

/**
 * @typedef {object} SearchPropertiesStyleControl
 *
 * @property {StyleControlProperties} template
 *
 *  Default colorize button properties. <p/>
 *
 * @property {Object.<string,StyleControlProperties>} buttons
 *
 *  Properties for each colorize button. <p/>
 */

/**
 * @typedef {object} SearchPropertiesStyle
 *
 * @property {ElementProperties} container
 *
 *  Properties for the style button tray. <p/>
 *
 * @property {SearchPropertiesStyleControl} control
 */

/**
 * @typedef {object} SearchProperties
 *
 * @property {SearchPropertiesType}   type
 * @property {SearchPropertiesFilter} Filter
 * @property {SearchPropertiesStyle}  Style
 */

/**
 * @typedef {object} DownloadFailureMsg
 *
 * @property {string} class
 * @property {string} prefix        Prefix for download failure message labels.
 * @property {string} canceled      Failure message for user-canceled download.
 * @property {string} role_failure  Message for authorization failure.
 * @property {string} sign_in       Message for authentication failure.
 * @property {string} unknown       Unknown download failure.
 */

/**
 * @typedef {object} DownloadProperties
 *
 * @property {ElementProperties}  probe
 * @property {ElementProperties}  download
 * @property {ElementProperties}  button    Artifact download button.
 * @property {ElementProperties}  progress  Artifact download progress.
 * @property {DownloadFailureMsg} failure   Artifact download failure message.
 */

/**
 * @typedef {object} RecordControl
 *
 * @property {string} class
 */

/**
 * @typedef {object} RecordFeature
 *
 * @property {string}        class
 * @property {RecordControl} Control
 */

/**
 * @typedef {object} RecordProperties
 *
 * @property {RecordFeature} GroupPanel
 *
 *  Selection for type of model records to show. <p/>
 *
 * @property {RecordFeature} ListFilter
 *
 *  Model records filter radio button panel. <p/>
 *
 * @property {RecordFeature} FilterOptions
 *
 *  Debug-only filter option panel. <p/>
 *
 * @property {RecordControl} List
 *
 *  Container for a listing of model records. <p/>
 *
 * @property {string[]} StateGroup
 *
 *  Workflow state groups. <p/>
 */

/**
 * General controller endpoints.
 *
 * @typedef {object} PathProperties
 *
 * @property {string} index
 *
 *  The endpoint for listing submissions. <p/>
 *
 * @property {string} show
 *
 *  Display a single item. <p/>
 *
 * @property {string} [new]
 *
 *  The new entry creation form. <p/>
 *
 * @property {string} [create]
 *
 *  The POST endpoint for creating a database entry for the uploaded file. <p/>
 *
 * @property {string} [edit]
 *
 *  The existing entry modification form. <p/>
 *
 * @property {string} [update]
 *
 *  The POST endpoint for modifying a database entry for the uploaded file. <p/>
 *
 * @property {string} [delete]
 *
 *  <p/>
 *
 * @property {string} [destroy]
 *
 *  <p/>
 *
 * @property {string} [renew]
 *
 *  The POST endpoint for generating a fresh database entry. <p/>
 *
 * @property {string} [reedit]
 *
 *  The POST endpoint for re-starting an edit workflow on an existing database
 *  entry. <p/>
 *
 * @property {string} [cancel]
 *
 *  The endpoint for canceling a submission. <p/>
 *
 * @property {string} [upload]
 *
 *  Shrine's upload endpoint (the server route to which uploads are
 *  directed). <p/>
 */

/**
 * @typedef {object} ModelProperties
 *
 * @property {PathProperties}               Path
 * @property {UploaderProperties}           Uploader
 * @property {ControllerActionProperties}   Action
 * @property {FilterProperties}             Filter
 * @property {StatusProperties}             Status
 * @property {MimeProperties}               Mime
 * @property {FieldProperties}              Field
 * @property {RecordProperties}             Record
 * @property {Object.<string,StringTable>}  [Label]
 * @property {object}                       [Option]
 */

/**
 * @typedef {object} AssetOverrides
 *
 * @property {object} OverrideScriptSettings
 * @property {string} Image_placeholder_asset
 */

/**
 * @typedef {object} AnalyticsProperties
 *
 * @property {boolean} enabled
 * @property {string}  site
 * @property {string}  tracker_url
 */

/**
 * @typedef {Object.<string,boolean>} Flags
 */

/**
 * @typedef {Flags} DebugFlags
 *
 * @property {boolean} JS_DEBUG_ACCESSIBILITY
 * @property {boolean} JS_DEBUG_ADVANCED_SEARCH
 * @property {boolean} JS_DEBUG_BASE_CLASS
 * @property {boolean} JS_DEBUG_BIB_LOOKUP
 * @property {boolean} JS_DEBUG_CABLE_CHANNEL
 * @property {boolean} JS_DEBUG_CABLE_CONSUMER
 * @property {boolean} JS_DEBUG_CALLBACKS
 * @property {boolean} JS_DEBUG_CHANNEL_LOOKUP
 * @property {boolean} JS_DEBUG_CHANNEL_REQUEST
 * @property {boolean} JS_DEBUG_CHANNEL_RESPONSE
 * @property {boolean} JS_DEBUG_CHANNEL_SUBMIT
 * @property {boolean} JS_DEBUG_CLIENT_DEBUG
 * @property {boolean} JS_DEBUG_DATABASE
 * @property {boolean} JS_DEBUG_DOWNLOAD
 * @property {boolean} JS_DEBUG_FLASH
 * @property {boolean} JS_DEBUG_GRIDS
 * @property {boolean} JS_DEBUG_IFRAME
 * @property {boolean} JS_DEBUG_IMAGES
 * @property {boolean} JS_DEBUG_INLINE_POPUP
 * @property {boolean} JS_DEBUG_LOOKUP_MODAL
 * @property {boolean} JS_DEBUG_LOOKUP_REQUEST
 * @property {boolean} JS_DEBUG_LOOKUP_RESPONSE
 * @property {boolean} JS_DEBUG_MANIFESTS
 * @property {boolean} JS_DEBUG_MANIFEST_EDIT
 * @property {boolean} JS_DEBUG_MANIFEST_REMIT
 * @property {boolean} JS_DEBUG_MATH_DETECTIVE
 * @property {boolean} JS_DEBUG_MENU
 * @property {boolean} JS_DEBUG_MODAL_BASE
 * @property {boolean} JS_DEBUG_MODAL_DIALOG
 * @property {boolean} JS_DEBUG_MODAL_HOOKS
 * @property {boolean} JS_DEBUG_MODEL_FORM
 * @property {boolean} JS_DEBUG_NAV_GROUP
 * @property {boolean} JS_DEBUG_OVERLAY
 * @property {boolean} JS_DEBUG_PANEL
 * @property {boolean} JS_DEBUG_QUEUE
 * @property {boolean} JS_DEBUG_RAILS
 * @property {boolean} JS_DEBUG_RECORDS
 * @property {boolean} JS_DEBUG_SCROLL
 * @property {boolean} JS_DEBUG_SEARCH
 * @property {boolean} JS_DEBUG_SEARCH_ANALYSIS
 * @property {boolean} JS_DEBUG_SEARCH_IN_PROGRESS
 * @property {boolean} JS_DEBUG_SESSION
 * @property {boolean} JS_DEBUG_SETUP
 * @property {boolean} JS_DEBUG_SKIP_NAV
 * @property {boolean} JS_DEBUG_SUBMIT_MODAL
 * @property {boolean} JS_DEBUG_SUBMIT_REQUEST
 * @property {boolean} JS_DEBUG_SUBMIT_RESPONSE
 * @property {boolean} JS_DEBUG_TABLE
 * @property {boolean} JS_DEBUG_TURBOLINKS
 * @property {boolean} JS_DEBUG_UPLOADER
 * @property {boolean} JS_DEBUG_XHR
 *
 * @see file:config/locales/env_var.en.yml "en.emma.env_var._javascript"
 */

// ============================================================================
// Application settings
// ============================================================================

/**
 * Values taken from the Rails project via the asset pipeline. <p/>
 *
 * Note that a change to any of the values from Rails will require either
 * recompiling the assets or a dynamic override via #page_script_settings.
 *
 * @type {object}
 *
 * @property {boolean}              APP_DEBUG
 * @property {string}               RAILS_ENV
 * @property {boolean}              DEPLOYED
 * @property {string}               SESSION_ID
 * @property {boolean}              SEARCH_ANALYSIS
 *
 * @property {Flags}                Debug
 * @property {RepositoryProperties} Repo
 * @property {AnalyticsProperties}  Analytics
 *
 * @property {FieldProperties}      Field
 * @property {ImageProperties}      Image
 * @property {PanelProperties}      Panel
 * @property {TreeProperties}       Tree
 * @property {GridProperties}       Grid
 * @property {PopupProperties}      Popup
 * @property {ScrollProperties}     Scroll
 * @property {SearchProperties}     Search
 * @property {DownloadProperties}   Download
 * @property {ActionProperties}     Lookup
 * @property {ModelProperties}      Org
 * @property {ModelProperties}      User
 * @property {ModelProperties}      Account
 * @property {ModelProperties}      Enrollment
 * @property {ModelProperties}      Upload
 * @property {ModelProperties}      Downloads
 * @property {ModelProperties}      Manifest
 * @property {ModelProperties}      ManifestItem
 *
 * @property {object}               Terms
 */
export const Emma = (function() {

    // ========================================================================
    // Asset precompile overrides
    // ========================================================================

    // noinspection JSUnresolvedVariable
    /**
     * The server passes current information via a `<script>` tag that is
     * inserted before "application.js" in a global location that will be
     * accessible from any ES6 module.
     *
     * @type {AssetOverrides}
     *
     * @see "HeadHelper::Scripts#page_script_settings"
     */
    const ASSET_OVERRIDES   = { ...window.ASSET_OVERRIDES };
    const setting_overrides = ASSET_OVERRIDES.OverrideScriptSettings  || {};
    const image_placeholder = ASSET_OVERRIDES.Image_placeholder_asset || "";

    // ========================================================================
    // General settings (at the time of asset creation).
    // ========================================================================

    /** @type {string} */
    const RAILS_ENV =       'production',
          SESSION_ID =      "";

    /** @type {boolean} */
    const DEPLOYED =        b$('false'),
          SEARCH_ANALYSIS = b$('true'),
          APP_DEBUG =       false;

    // ========================================================================
    // General information
    // ========================================================================

    /** @type {DebugFlags} */
    const Debug = o$('{"JS_DEBUG_ACCESSIBILITY":true,"JS_DEBUG_ADVANCED_SEARCH":true,"JS_DEBUG_BASE_CLASS":false,"JS_DEBUG_BIB_LOOKUP":true,"JS_DEBUG_CABLE_CHANNEL":true,"JS_DEBUG_CABLE_CONSUMER":true,"JS_DEBUG_CALLBACKS":false,"JS_DEBUG_CHANNEL_LOOKUP":true,"JS_DEBUG_CHANNEL_REQUEST":true,"JS_DEBUG_CHANNEL_RESPONSE":true,"JS_DEBUG_CHANNEL_SUBMIT":true,"JS_DEBUG_CLIENT_DEBUG":false,"JS_DEBUG_DATABASE":false,"JS_DEBUG_DOWNLOAD":true,"JS_DEBUG_FLASH":true,"JS_DEBUG_GRIDS":true,"JS_DEBUG_IFRAME":true,"JS_DEBUG_IMAGES":true,"JS_DEBUG_INLINE_POPUP":false,"JS_DEBUG_LOOKUP_MODAL":true,"JS_DEBUG_LOOKUP_REQUEST":true,"JS_DEBUG_LOOKUP_RESPONSE":true,"JS_DEBUG_MANIFESTS":true,"JS_DEBUG_MANIFEST_EDIT":true,"JS_DEBUG_MANIFEST_REMIT":true,"JS_DEBUG_MATH_DETECTIVE":false,"JS_DEBUG_MENU":true,"JS_DEBUG_MODAL_BASE":true,"JS_DEBUG_MODAL_DIALOG":true,"JS_DEBUG_MODAL_HOOKS":false,"JS_DEBUG_MODEL_FORM":true,"JS_DEBUG_NAV_GROUP":true,"JS_DEBUG_OVERLAY":false,"JS_DEBUG_PANEL":true,"JS_DEBUG_QUEUE":false,"JS_DEBUG_RAILS":true,"JS_DEBUG_RECORDS":true,"JS_DEBUG_SCROLL":true,"JS_DEBUG_SEARCH":false,"JS_DEBUG_SEARCH_ANALYSIS":false,"JS_DEBUG_SEARCH_IN_PROGRESS":true,"JS_DEBUG_SESSION":false,"JS_DEBUG_SETUP":true,"JS_DEBUG_SKIP_NAV":true,"JS_DEBUG_SUBMIT_MODAL":true,"JS_DEBUG_SUBMIT_REQUEST":true,"JS_DEBUG_SUBMIT_RESPONSE":true,"JS_DEBUG_TABLE":true,"JS_DEBUG_TURBOLINKS":true,"JS_DEBUG_UPLOADER":true,"JS_DEBUG_XHR":true}');

    /** @type {RepositoryProperties} */
    const Repo = {
        name:               o$('{"emma":"EMMA","ace":"ACE","internetArchive":"Internet Archive","openAlex":"OpenAlex","bibliovault_ump":"University of Michigan Press","biblioVault":"University of Michigan Press"}'),
        default:            'emma',
        partner:            a$('[]'),
    };

    /** @type {AnalyticsProperties} */
    const Analytics = {
        enabled:            b$('false'),
        site:               '53',
        tracker_url:        'https://analytics.lib.virginia.edu/matomo.php',
    };

    // ========================================================================
    // Feature settings
    // ========================================================================

    /** @type {FieldProperties} */
    const Field = {
        empty:              '–',
        deleted:            '',
    };

    /** @type {ImageProperties} */
    const Image = {
        placeholder: {
            alt:            '',
            class:          'placeholder',
            asset:          image_placeholder,
        },
    };

    /** @type {PanelProperties} */
    const Panel = {
        opener: {
            label:          'More&nbsp;<span aria-hidden="true" class="symbol">▼</span>',
            tooltip:        'See more',
        },
        closer: {
            label:          'Less&nbsp;<span aria-hidden="true" class="symbol">▲</span>',
            tooltip:        'See less',
        },
    };

    /** @type {TreeProperties} */
    const Tree = {
        opener: {
            label:          '<span aria-hidden="true" class="symbol">▶</span>',
            tooltip:        'Open',
        },
        closer: {
            label:          '<span aria-hidden="true" class="symbol">▼</span>',
            tooltip:        'Close',
        },
    };

    /** @type {GridProperties} */
    const Grid = {
        Headers:            o$('{"column":{"opener":{"tooltip":"Show details about each record"},"closer":{"tooltip":"Make this column take up less space"},"label":"➤"},"row":{"opener":{"tooltip":"Show details about each column data type"},"closer":{"tooltip":"Minimize this row"},"label":"➤"}}'),
        Icons:              o$('{"lookup":{"icon":"🔍","tooltip":null,"path":"button","auto":true,"enabled":true,"if_enabled":{"tooltip":"Lookup bibliographic metadata for this item"},"if_disabled":{"tooltip":"Please supply either a standard identifier (ISBN, DOI, etc) or a title and an author for this item"}},"delete":{"icon":"✖","tooltip":null,"path":"button","auto":true,"enabled":true,"if_enabled":{"tooltip":"Delete this item"},"if_disabled":{"tooltip":"Cannot delete the last remaining item of a manifest. If this item really needs to be deleted, insert an empty item before deleting this one."}},"insert":{"icon":"➕","tooltip":null,"path":"button","auto":true,"enabled":true,"if_enabled":{"tooltip":"Insert a row after this item"},"if_disabled":{"tooltip":"Unable to insert a row after this item"}}}'),
    };

    /** @type {PopupProperties} */
    const Popup = {
        button: {
            class:          'popup-toggle',
        },
        panel: {
            class:          'popup-panel',
        },
        closer: {
            class:          'closer',
        },
        controls: {
            class:          'popup-controls',
        },
        deferred: {
            class:          'deferred',
        },
        hidden: {
            class:          'hidden',
        },
    };

    /** @type {ScrollProperties} */
    const Scroll = {
        target:             o$('{"class":"scroll-to-top-target"}'),
        button:             o$('{"type":"button","class":"scroll-to-top","label":"▲","tooltip":"Go back to the top of the main content area"}'),
        down:               o$('{"type":"button","class":"scroll-down-to-top","label":"▼","tooltip":"Align with the top of the main content area"}'),
    };

    /** @type {SearchProperties} */
    const Search = {
        type:               o$('{"about":{"q":{"url_param":"q","name":"Keyword","label":"Search terms:","tooltip":"Search for one or more keywords matching anywhere in the description of entries","placeholder":"Enter search terms..."}},"account":{"like":{"name":"Filter","label":"Filter by account:","placeholder":"Partial email or name...","url_param":"like"},"q":{"name":"Filter","label":"Filter by account:","placeholder":"Partial email or name...","url_param":"q"}},"data":{"q":{"url_param":"q","name":"Keyword","label":"Search terms:","tooltip":"Search for one or more keywords matching anywhere in the description of entries","placeholder":"Enter search terms..."}},"download":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"enrollment":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"health":{"q":{"url_param":"q","name":"Keyword","label":"Search terms:","tooltip":"Search for one or more keywords matching anywhere in the description of entries","placeholder":"Enter search terms..."}},"help":{"q":{"url_param":"q","name":"Keyword","label":"Search terms:","tooltip":"Search for one or more keywords matching anywhere in the description of entries","placeholder":"Enter search terms..."}},"home":{"q":{"url_param":"q","name":"Keyword","label":"Search terms:","tooltip":"Search for one or more keywords matching anywhere in the description of entries","placeholder":"Enter search terms..."}},"manifest":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"manifest_item":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"org":{"like":{"name":"Filter","label":"Filter by account:","placeholder":"Partial email or name...","url_param":"like"},"q":{"name":"Filter","label":"Filter by account:","placeholder":"Partial email or name...","url_param":"q"}},"search":{"identifier":{"url_param":"identifier","name":"ISBN / DOI / etc.","label":"Standard identifier:","tooltip":"Search for creative works or specific editions/issues by a standard identifier (ISBN, DOI, OCLC, UPC, etc.)","placeholder":"Enter an identifier..."},"title":{"url_param":"title","name":"Title","label":"Title terms:","tooltip":"Search for one or more terms matching the title of a work","placeholder":"Enter title terms..."},"creator":{"url_param":"creator","name":"Creator","label":"Creator terms:","tooltip":"Search for one or more terms matching the author or creator of a work","placeholder":"Enter author/creator terms..."},"publisher":{"url_param":"publisher","name":"Publisher","label":"Publisher terms:","tooltip":"Search for one or more terms matching the publisher of a work","placeholder":"Enter publisher terms..."},"q":{"url_param":"q","name":"Keyword","label":"Search terms:","tooltip":"Search for one or more keywords matching anywhere in the description of entries","placeholder":"Enter search terms..."}},"search_call":{"like":{"name":"Filter","label":"Filter by query or filter:","placeholder":"Enter query or filter...","url_param":"like"},"q":{"name":"Filter","label":"Filter by query or filter:","placeholder":"Enter query or filter...","url_param":"q"}},"sys":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"tool":{"q":{"url_param":"q","name":"Keyword","label":"Search terms:","tooltip":"Search for one or more keywords matching anywhere in the description of entries","placeholder":"Enter search terms..."}},"upload":{"prefix":{"name":"Prefix","label":"Limit by object key prefix:","placeholder":"Object key prefix...","url_param":"prefix"}},"user":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"user_sessions":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"user_passwords":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"user_registrations":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"user_confirmations":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"user_unlocks":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}},"user_omniauth_callbacks":{"like":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"like"},"q":{"name":"Filter","label":"Filter by term:","placeholder":"Partial field value...","url_param":"q"}}}'),
        Filter: {
            control:        o$('{"opener":{"label":"More <span aria-hidden=%5C%22true%5C%22 class=%5C%22symbol%5C%22>▼</span>","tooltip":"Show additional search filters"},"closer":{"label":"Less <span aria-hidden=%5C%22true%5C%22 class=%5C%22symbol%5C%22>▲</span>","tooltip":"Hide additional search filters"}}'),
        },
        Style: {
            container: {
                class:      'button-tray',
            },
            control: {
                template:   o$('{"label":"Mark","class":"colorize-button","ident":"metadata field","field":"","tooltip":"Mark entries with the same %{ident} in the same color","enabled":"debug_only"}'),
                buttons:    o$('{"restore":{"label":"Debug","class":"restore-button","tooltip":"Click to turn off debugging controls and return to normal display of search results","enabled":["debug_only"]},"by_repo_id":{"label":"Repo ID","class":"colorize-button by_repo_id","field":"field-RepositoryRecordId","tooltip":"Mark entries with the same %5C%22repository record ID%5C%22 in the same color","enabled":["dev_only","debug_only"]},"by_identifier":{"label":"ISBN","class":"colorize-button by_identifier","field":"field-Identifier","tooltip":"Mark entries with the same standard identifier in the same color","enabled":["dev_only","debug_only"]},"by_title_text":{"label":"Title","class":"colorize-button by_title_text","field":"","tooltip":"Mark entries with the same title text in the same color","enabled":["dev_only","debug_only"]},"by_title_id":{"label":"Title ID","class":"colorize-button by_title_id","field":"field-TitleId","tooltip":"Mark entries with the same %5C%22title ID%5C%22 in the same color","enabled":["debug_only"]},"field_groups":{"label":"Fields","class":"field_groups-button","tooltip":"Highlight field groups","enabled":["debug_only"]},"format_counts":{"label":"Formats","class":"format_counts-button","tooltip":"Show/hide format counts","enabled":["title_only","debug_only"]},"collapsed":{"label":"Collapse","class":"collapsed-button","tooltip":"Collapse/expand all search result items","enabled":["file_only","debug_only"]}}'),
            },
        },
    };

    /** @type {DownloadProperties} */
    const Download = {
        probe: {
            class:          'probe',
        },
        download: {
            class:          'download',
            text:           "Currently downloading or already downloaded", // TODO: I18n
        },
        button: {
            class:          'button',
        },
        progress: {
            class:          'progress',
            image: {
                alt:        'Downloading...',
            }
        },
        failure: {
            class:          'failure',
            prefix:         'Failed',
            canceled:       'Canceled',
            role_failure:   'Accounts with the %{role} role are not authorized to download',
            sign_in:        'You must sign in to EMMA for this item',
            unknown:        'unknown error',
        },
    };

    /** @type {ActionProperties} */
    const Lookup =          o$('{"label":"Lookup","tooltip":"Lookup bibliographic information","if_enabled":{"tooltip":"Try to fill in missing bibliographic information from external search services"},"if_disabled":{"tooltip":"Please supply either a standard identifier (ISBN, DOI, etc) or a title and an author"}}');

    /** @type {ModelProperties} */
    const Org =             o$('{"Action":{"new":{"submit":{"label":"Create","if_enabled":{"tooltip":"Create the new EMMA Member Organization"},"if_disabled":{"tooltip":"Required information is still needed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do not create this entry (or start over)"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"edit":{"submit":{"label":"Update","if_enabled":{"tooltip":"Modify this EMMA Member Organization"},"if_disabled":{"tooltip":"No valid changes have been made yet"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Discard these changes"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"delete":{"submit":{"label":"Delete","if_enabled":{"tooltip":"Remove this EMMA Member Organization"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Keep this EMMA Member Organization"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}}},"Filter":{"available":{"label":"All fields","label_narrow":"All","tooltip":"Reveal all data fields"},"invalid":{"label":"Incomplete fields","label_narrow":"Incomplete","tooltip":"Show fields that require attention"},"filled":{"label":"Completed fields","label_narrow":"Completed","tooltip":"Show fields that have data"},"all":{"label":"All plus internal-use fields","label_narrow":"All++","tooltip":"Show all record fields including read-only fields","role":"administrator"}},"Status":{"required":{"label":"⚠","spoken":"warning icon","tooltip":"%{this} is a required field"},"invalid":{"label":"⚠","spoken":"warning icon","tooltip":"The provided value is invalid"},"valid":{"label":"✔","spoken":"checkmark icon","tooltip":"The provided value is valid"},"disabled":{"label":"✖","spoken":"X icon"},"blank":{"label":" "}},"Uploader":null,"Record":{"List":{"class":"org-list"},"FilterOptions":{"Control":{}},"GroupPanel":{"Control":{}},"ListFilter":{"Control":{}}},"Mime":{"to_fmt":{"application/epub+zip":["epub"],"application/epub-file":["epub"],"application/pdf":["pdf"],"application/vnd.pdf":["pdf"],"application/x-pdf":["pdf"],"text/pdf":["pdf"],"text/x-pdf":["pdf"],"application/msword":["word"],"application/vnd.ms-word":["word"],"application/vnd.openxmlformats-officedocument.wordprocessingml.document":["word"],"application/rtf":["rtf"],"text/rtf":["rtf"],"application/html":["html"],"application/xhtml+xml":["html"],"application/x-mimearchive":["html"],"message/rfc822":["html"],"multipart/related":["html"],"application/x-tex":["tex"],"application/x-latex":["latex"],"application/x-dtbook+xml":["daisy"],"application/x-daisy":["daisy","daisyAudio"],"application/x-dtbook-xml":["daisyAudio"],"application/x-brf":["brf"],"application/x-braille":["braille"],"application/kurzweil":["kurzweil"],"application/x-tactile":["tactile"]}},"Path":{"index":"/org","show":"/org/show/$%7Bid%7D","new":"/org/new","create":"/org/create","edit":"/org/edit/$%7Bid%7D","update":"/org/update/$%7Bid%7D","delete":"/org/delete/$%7Bid%7D","destroy":"/org/destroy/$%7Bid%7D"}}'),
          User =            o$('{"Action":{"new":{"submit":{"label":"Create","if_enabled":{"tooltip":"Create the new EMMA user account"},"if_disabled":{"tooltip":"Required information is still needed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do not create this entry (or start over)"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"edit":{"submit":{"label":"Update","if_enabled":{"tooltip":"Modify this EMMA user account"},"if_disabled":{"tooltip":"No valid changes have been made yet"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Discard these changes"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"delete":{"submit":{"label":"Delete","if_enabled":{"tooltip":"Remove this EMMA user account"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Keep this EMMA user account"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}}},"Filter":{"available":{"label":"All fields","label_narrow":"All","tooltip":"Reveal all data fields"},"invalid":{"label":"Incomplete fields","label_narrow":"Incomplete","tooltip":"Show fields that require attention"},"filled":{"label":"Completed fields","label_narrow":"Completed","tooltip":"Show fields that have data"},"all":{"label":"All plus internal-use fields","label_narrow":"All++","tooltip":"Show all record fields including read-only fields","role":"administrator"}},"Status":{"required":{"label":"⚠","spoken":"warning icon","tooltip":"%{this} is a required field"},"invalid":{"label":"⚠","spoken":"warning icon","tooltip":"The provided value is invalid"},"valid":{"label":"✔","spoken":"checkmark icon","tooltip":"The provided value is valid"},"disabled":{"label":"✖","spoken":"X icon"},"blank":{"label":" "}},"Uploader":null,"Record":{"List":{"class":"user-list"},"FilterOptions":{"Control":{}},"GroupPanel":{"Control":{}},"ListFilter":{"Control":{}}},"Mime":{"to_fmt":{"application/epub+zip":["epub"],"application/epub-file":["epub"],"application/pdf":["pdf"],"application/vnd.pdf":["pdf"],"application/x-pdf":["pdf"],"text/pdf":["pdf"],"text/x-pdf":["pdf"],"application/msword":["word"],"application/vnd.ms-word":["word"],"application/vnd.openxmlformats-officedocument.wordprocessingml.document":["word"],"application/rtf":["rtf"],"text/rtf":["rtf"],"application/html":["html"],"application/xhtml+xml":["html"],"application/x-mimearchive":["html"],"message/rfc822":["html"],"multipart/related":["html"],"application/x-tex":["tex"],"application/x-latex":["latex"],"application/x-dtbook+xml":["daisy"],"application/x-daisy":["daisy","daisyAudio"],"application/x-dtbook-xml":["daisyAudio"],"application/x-brf":["brf"],"application/x-braille":["braille"],"application/kurzweil":["kurzweil"],"application/x-tactile":["tactile"]}},"Path":{"index":"/users","new":"/users/new","create":"/users/create","edit":"/users/edit/$%7Bid%7D","update":"/users/update/$%7Bid%7D"}}'),
          Account =         o$('{"Action":{"new":{"submit":{"label":"Create","if_enabled":{"tooltip":"Create the new EMMA user account"},"if_disabled":{"tooltip":"Required information is still needed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do not create this entry (or start over)"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"edit":{"submit":{"label":"Update","if_enabled":{"tooltip":"Modify this EMMA user account"},"if_disabled":{"tooltip":"No valid changes have been made yet"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Discard these changes"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"delete":{"submit":{"label":"Delete","if_enabled":{"tooltip":"Remove this EMMA user account"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Keep this EMMA user account"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}}},"Filter":{"available":{"label":"All fields","label_narrow":"All","tooltip":"Reveal all data fields"},"invalid":{"label":"Incomplete fields","label_narrow":"Incomplete","tooltip":"Show fields that require attention"},"filled":{"label":"Completed fields","label_narrow":"Completed","tooltip":"Show fields that have data"},"all":{"label":"All plus internal-use fields","label_narrow":"All++","tooltip":"Show all record fields including read-only fields","role":"administrator"}},"Status":{"required":{"label":"⚠","spoken":"warning icon","tooltip":"%{this} is a required field"},"invalid":{"label":"⚠","spoken":"warning icon","tooltip":"The provided value is invalid"},"valid":{"label":"✔","spoken":"checkmark icon","tooltip":"The provided value is valid"},"disabled":{"label":"✖","spoken":"X icon"},"blank":{"label":" "}},"Uploader":null,"Record":{"List":{"class":"account-list"},"FilterOptions":{"Control":{}},"GroupPanel":{"Control":{}},"ListFilter":{"Control":{}}},"Mime":{"to_fmt":{"application/epub+zip":["epub"],"application/epub-file":["epub"],"application/pdf":["pdf"],"application/vnd.pdf":["pdf"],"application/x-pdf":["pdf"],"text/pdf":["pdf"],"text/x-pdf":["pdf"],"application/msword":["word"],"application/vnd.ms-word":["word"],"application/vnd.openxmlformats-officedocument.wordprocessingml.document":["word"],"application/rtf":["rtf"],"text/rtf":["rtf"],"application/html":["html"],"application/xhtml+xml":["html"],"application/x-mimearchive":["html"],"message/rfc822":["html"],"multipart/related":["html"],"application/x-tex":["tex"],"application/x-latex":["latex"],"application/x-dtbook+xml":["daisy"],"application/x-daisy":["daisy","daisyAudio"],"application/x-dtbook-xml":["daisyAudio"],"application/x-brf":["brf"],"application/x-braille":["braille"],"application/kurzweil":["kurzweil"],"application/x-tactile":["tactile"]}},"Path":{"index":"/users","show":"/account/show/$%7Bid%7D","new":"/account/new","create":"/account/create","edit":"/account/edit/$%7Bid%7D","update":"/account/update/$%7Bid%7D","delete":"/account/delete/$%7Bid%7D","destroy":"/account/destroy/$%7Bid%7D"}}'),
          Enrollment =      o$('{"Action":{"new":{"submit":{"label":"Send","if_enabled":{"tooltip":"Send the EMMA enrollment request"},"if_disabled":{"tooltip":"Required information is still needed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do not send this entry"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"edit":{"submit":{"label":"Update","if_enabled":{"tooltip":"Modify this enrollment request"},"if_disabled":{"tooltip":"No valid changes have been made yet"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Discard these changes"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"delete":{"submit":{"label":"Delete","if_enabled":{"tooltip":"Remove this enrollment request"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Keep this enrollment request"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}}},"Filter":{"available":{"label":"All fields","label_narrow":"All","tooltip":"Reveal all data fields"},"invalid":{"label":"Incomplete fields","label_narrow":"Incomplete","tooltip":"Show fields that require attention"},"filled":{"label":"Completed fields","label_narrow":"Completed","tooltip":"Show fields that have data"},"all":{"label":"All plus internal-use fields","label_narrow":"All++","tooltip":"Show all record fields including read-only fields","role":"administrator"}},"Status":{"required":{"label":"⚠","spoken":"warning icon","tooltip":"%{this} is a required field"},"invalid":{"label":"⚠","spoken":"warning icon","tooltip":"The provided value is invalid"},"valid":{"label":"✔","spoken":"checkmark icon","tooltip":"The provided value is valid"},"disabled":{"label":"✖","spoken":"X icon"},"blank":{"label":" "}},"Uploader":null,"Record":{"List":{"class":"enrollment-list"},"FilterOptions":{"Control":{}},"GroupPanel":{"Control":{}},"ListFilter":{"Control":{}}},"Mime":{"to_fmt":{"application/epub+zip":["epub"],"application/epub-file":["epub"],"application/pdf":["pdf"],"application/vnd.pdf":["pdf"],"application/x-pdf":["pdf"],"text/pdf":["pdf"],"text/x-pdf":["pdf"],"application/msword":["word"],"application/vnd.ms-word":["word"],"application/vnd.openxmlformats-officedocument.wordprocessingml.document":["word"],"application/rtf":["rtf"],"text/rtf":["rtf"],"application/html":["html"],"application/xhtml+xml":["html"],"application/x-mimearchive":["html"],"message/rfc822":["html"],"multipart/related":["html"],"application/x-tex":["tex"],"application/x-latex":["latex"],"application/x-dtbook+xml":["daisy"],"application/x-daisy":["daisy","daisyAudio"],"application/x-dtbook-xml":["daisyAudio"],"application/x-brf":["brf"],"application/x-braille":["braille"],"application/kurzweil":["kurzweil"],"application/x-tactile":["tactile"]}},"Path":{"index":"/enrollment","show":"/enrollment/show/$%7Bid%7D","new":"/enrollment/new","create":"/enrollment/create","edit":"/enrollment/edit/$%7Bid%7D","update":"/enrollment/update/$%7Bid%7D","delete":"/enrollment/delete/$%7Bid%7D","destroy":"/enrollment/destroy/$%7Bid%7D"}}'),
          Upload =          o$('{"Action":{"new":{"submit":{"label":"Upload","if_enabled":{"tooltip":"Create the new EMMA entry"},"if_disabled":{"tooltip":"Required information is still needed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do not create this entry (or start over)"},"if_disabled":{"tooltip":"Not able to cancel at this point"}},"select":{"label":"Select file","if_enabled":{"tooltip":"As many fields as possible will be filled-in by information extracted from your file"},"if_disabled":{"tooltip":"Cancel this upload before selecting a different file"}}},"edit":{"submit":{"label":"Update","if_enabled":{"tooltip":"Modify this EMMA entry"},"if_disabled":{"tooltip":"No valid changes have been made yet"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Discard these changes"},"if_disabled":{"tooltip":"Not able to cancel at this point"}},"select":{"label":"Replacement file","if_enabled":{"tooltip":"Provide an updated version of this file"},"if_disabled":{"tooltip":"Cancel this upload before selecting a different file"}}},"delete":{"submit":{"label":"Delete","if_enabled":{"tooltip":"Remove this entry from EMMA"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Keep this EMMA entry"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"bulk_new":{"submit":{"label":"Begin","if_enabled":{"tooltip":"Submit the data file to begin uploading"},"if_disabled":{"tooltip":"First provide a data file"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do nothing and return to the previous screen"},"if_disabled":{"tooltip":"Not able to cancel at this point"}},"select":{"label":"Select file","if_enabled":{"tooltip":"Choose a file from your workstation"},"if_disabled":{"tooltip":"Cancel this upload before selecting a different file"}}},"bulk_edit":{"submit":{"label":"Begin","if_enabled":{"tooltip":"Submit the data file to begin uploading"},"if_disabled":{"tooltip":"First provide a data file"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do nothing and return to the previous screen"},"if_disabled":{"tooltip":"Not able to cancel at this point"}},"select":{"label":"Select file","if_enabled":{"tooltip":"Choose a file from your workstation"},"if_disabled":{"tooltip":"Cancel this upload before selecting a different file"}}},"bulk_delete":{"submit":{"label":"Continue","if_enabled":{"tooltip":"Validate entries to be removed"},"if_disabled":{"tooltip":"Required information is still needed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do nothing and return to the previous screen"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}}},"Filter":{"available":{"label":"All fields","label_narrow":"All","tooltip":"Reveal all data fields"},"invalid":{"label":"Incomplete fields","label_narrow":"Incomplete","tooltip":"Show fields that require attention"},"filled":{"label":"Completed fields","label_narrow":"Completed","tooltip":"Show fields that have data"},"all":{"label":"All plus internal-use fields","label_narrow":"All++","tooltip":"Show all record fields including read-only fields","role":"administrator"}},"Status":{"required":{"label":"⚠","spoken":"warning icon","tooltip":"%{this} is a required field"},"invalid":{"label":"⚠","spoken":"warning icon","tooltip":"The provided value is invalid"},"valid":{"label":"✔","spoken":"checkmark icon","tooltip":"The provided value is valid"},"disabled":{"label":"✖","spoken":"X icon"},"blank":{"label":" "}},"Uploader":{"drag_target":"drag-drop-target","preview":"item-preview"},"Record":{"List":{"class":"upload-list"},"FilterOptions":{"class":"filter-options-panel","Control":{"class":"control"}},"GroupPanel":{"class":"select-group-panel","Control":{"class":"control"}},"ListFilter":{"class":"list-filter-panel","Control":{"class":"control"}},"StateGroup":["cancel","create","edit","remove","review","submission","finalization","done","pseudo","all"]},"Mime":{"to_fmt":{"application/epub+zip":["epub"],"application/epub-file":["epub"],"application/pdf":["pdf"],"application/vnd.pdf":["pdf"],"application/x-pdf":["pdf"],"text/pdf":["pdf"],"text/x-pdf":["pdf"],"application/msword":["word"],"application/vnd.ms-word":["word"],"application/vnd.openxmlformats-officedocument.wordprocessingml.document":["word"],"application/rtf":["rtf"],"text/rtf":["rtf"],"application/html":["html"],"application/xhtml+xml":["html"],"application/x-mimearchive":["html"],"message/rfc822":["html"],"multipart/related":["html"],"application/x-tex":["tex"],"application/x-latex":["latex"],"application/x-dtbook+xml":["daisy"],"application/x-daisy":["daisy","daisyAudio"],"application/x-dtbook-xml":["daisyAudio"],"application/x-brf":["brf"],"application/x-braille":["braille"],"application/kurzweil":["kurzweil"],"application/x-tactile":["tactile"]}},"Path":{"index":"/upload","show":"/upload/show/$%7Bid%7D","new":"/upload/new","create":"/upload/create","edit":"/upload/edit/$%7Bid%7D","update":"/upload/update/$%7Bid%7D","delete":"/upload/delete/$%7Bid%7D","destroy":"/upload/destroy/$%7Bid%7D","renew":"/upload/renew","reedit":"/upload/reedit","check":"/upload/check/$%7Bid%7D","cancel":"/upload/cancel","upload":"/upload/upload","bulk_index":"/upload/bulk","bulk_new":"/upload/bulk_new","bulk_create":"/upload/bulk","bulk_edit":"/upload/bulk_edit","bulk_update":"/upload/bulk","bulk_delete":"/upload/bulk_delete","bulk_destroy":"/upload/bulk"},"Option":{"SELECT_REPO":false}}'),
          Downloads =       o$('{"Action":{"new":{"submit":{"label":"Submit","if_enabled":{"tooltip":"Proceed with this action"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do nothing and return to the previous screen"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"edit":{"submit":{"label":"Submit","if_enabled":{"tooltip":"Proceed with this action"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do nothing and return to the previous screen"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}},"delete":{"submit":{"label":"Submit","if_enabled":{"tooltip":"Proceed with this action"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do nothing and return to the previous screen"},"if_disabled":{"tooltip":"Not able to cancel at this point"}}}},"Filter":{"available":{"label":"All fields","label_narrow":"All","tooltip":"Reveal all data fields"},"invalid":{"label":"Incomplete fields","label_narrow":"Incomplete","tooltip":"Show fields that require attention"},"filled":{"label":"Completed fields","label_narrow":"Completed","tooltip":"Show fields that have data"},"all":{"label":"All plus internal-use fields","label_narrow":"All++","tooltip":"Show all record fields including read-only fields","role":"administrator"}},"Status":{"required":{"label":"⚠","spoken":"warning icon","tooltip":"%{this} is a required field"},"invalid":{"label":"⚠","spoken":"warning icon","tooltip":"The provided value is invalid"},"valid":{"label":"✔","spoken":"checkmark icon","tooltip":"The provided value is valid"},"disabled":{"label":"✖","spoken":"X icon"},"blank":{"label":" "}},"Uploader":null,"Record":{"List":{"class":"download-list"},"FilterOptions":{"Control":{}},"GroupPanel":{"Control":{}},"ListFilter":{"Control":{}}},"Mime":{"to_fmt":{"application/epub+zip":["epub"],"application/epub-file":["epub"],"application/pdf":["pdf"],"application/vnd.pdf":["pdf"],"application/x-pdf":["pdf"],"text/pdf":["pdf"],"text/x-pdf":["pdf"],"application/msword":["word"],"application/vnd.ms-word":["word"],"application/vnd.openxmlformats-officedocument.wordprocessingml.document":["word"],"application/rtf":["rtf"],"text/rtf":["rtf"],"application/html":["html"],"application/xhtml+xml":["html"],"application/x-mimearchive":["html"],"message/rfc822":["html"],"multipart/related":["html"],"application/x-tex":["tex"],"application/x-latex":["latex"],"application/x-dtbook+xml":["daisy"],"application/x-daisy":["daisy","daisyAudio"],"application/x-dtbook-xml":["daisyAudio"],"application/x-brf":["brf"],"application/x-braille":["braille"],"application/kurzweil":["kurzweil"],"application/x-tactile":["tactile"]}},"Path":{"index":"/downloads","show":"/downloads/show/$%7Bid%7D","new":"/downloads/new","create":"/downloads/create","edit":"/downloads/edit/$%7Bid%7D","update":"/downloads/update/$%7Bid%7D","delete":"/downloads/delete/$%7Bid%7D","destroy":"/downloads/destroy/$%7Bid%7D"}}'),
          Manifest =        o$('{"Action":{"new":{"submit":{"label":"Save","if_enabled":{"tooltip":"Save the new manifest"},"if_disabled":{"tooltip":"No valid items have been created yet"}},"cancel":{"label":"Cancel","if_enabled":{"tooltip":"Discard this manifest and associated items"},"if_disabled":{"tooltip":"Not able to cancel right now"}},"import":{"label":"Import","if_enabled":{"tooltip":"Add rows from an external CSV file"},"if_disabled":{"tooltip":"Not able to import at this point"}},"export":{"label":"Export","if_enabled":{"tooltip":"Save a copy of this manifest in CSV format"},"if_disabled":{"tooltip":"Not able to export at this point"}},"submission":{"label":"Submit","if_enabled":{"tooltip":"Submit these items to EMMA"},"if_disabled":{"tooltip":"Not able to submit these items at this point"}}},"edit":{"submit":{"label":"Save","if_enabled":{"tooltip":"Keep all changes made since the last save"},"if_disabled":{"tooltip":"No valid changes have been made yet"}},"cancel":{"label":"Cancel","if_enabled":{"tooltip":"Discard all changes made since the last save"},"if_disabled":{"tooltip":"Not able to cancel right now"}},"import":{"label":"Import","if_enabled":{"tooltip":"Add rows from an external CSV file"},"if_disabled":{"tooltip":"Not able to import at this point"}},"export":{"label":"Export","if_enabled":{"tooltip":"Save a copy of this manifest in CSV format"},"if_disabled":{"tooltip":"Not able to export at this point"}},"submission":{"label":"Submit","if_enabled":{"tooltip":"Submit these items to EMMA"},"if_disabled":{"tooltip":"Not able to submit these items at this point"}}},"delete":{"submit":{"label":"Delete","if_enabled":{"tooltip":"Remove this manifest and all of its associated items"},"if_disabled":{"tooltip":"Not able to delete right now"}},"cancel":{"label":"Cancel","if_enabled":{"tooltip":"Keep this manifest"},"if_disabled":{"tooltip":"Not able to cancel right now"}}},"remit":{"start":{"label":"Start","if_enabled":{"tooltip":"Submit manifest items to become EMMA entries"},"if_disabled":{"tooltip":"Already submitting"}},"stop":{"label":"Cancel","if_enabled":{"tooltip":"Cancel the submission"},"if_disabled":{"tooltip":"No submission is active"}},"pause":{"label":"Pause","if_enabled":{"tooltip":"Pause the submission"},"if_disabled":{"tooltip":"Submission is already paused"}},"resume":{"label":"Resume","if_enabled":{"tooltip":"Resume the paused submission"},"if_disabled":{"tooltip":"Submission is not paused"}},"monitor":{"label":"Results","if_enabled":{"tooltip":"See details of submission results"},"if_disabled":{"tooltip":"Not able to view details right now"}},"file":{"label":"Files","tooltip":"Identify local files"}}},"Filter":{"available":{"label":"All fields","label_narrow":"All","tooltip":"Reveal all data fields"},"invalid":{"label":"Incomplete fields","label_narrow":"Incomplete","tooltip":"Show fields that require attention"},"filled":{"label":"Completed fields","label_narrow":"Completed","tooltip":"Show fields that have data"},"all":{"label":"All plus internal-use fields","label_narrow":"All++","tooltip":"Show all record fields including read-only fields","role":"administrator"}},"Status":{"required":{"label":"⚠","spoken":"warning icon","tooltip":"%{this} is a required field"},"invalid":{"label":"⚠","spoken":"warning icon","tooltip":"The provided value is invalid"},"valid":{"label":"✔","spoken":"checkmark icon","tooltip":"The provided value is valid"},"disabled":{"label":"✖","spoken":"X icon"},"blank":{"label":" "}},"Uploader":null,"Record":{"List":{"class":"manifest-list"},"FilterOptions":{"Control":{}},"GroupPanel":{"Control":{}},"ListFilter":{"Control":{}}},"Mime":{"to_fmt":{"application/epub+zip":["epub"],"application/epub-file":["epub"],"application/pdf":["pdf"],"application/vnd.pdf":["pdf"],"application/x-pdf":["pdf"],"text/pdf":["pdf"],"text/x-pdf":["pdf"],"application/msword":["word"],"application/vnd.ms-word":["word"],"application/vnd.openxmlformats-officedocument.wordprocessingml.document":["word"],"application/rtf":["rtf"],"text/rtf":["rtf"],"application/html":["html"],"application/xhtml+xml":["html"],"application/x-mimearchive":["html"],"message/rfc822":["html"],"multipart/related":["html"],"application/x-tex":["tex"],"application/x-latex":["latex"],"application/x-dtbook+xml":["daisy"],"application/x-daisy":["daisy","daisyAudio"],"application/x-dtbook-xml":["daisyAudio"],"application/x-brf":["brf"],"application/x-braille":["braille"],"application/kurzweil":["kurzweil"],"application/x-tactile":["tactile"]}},"Path":{"index":"/manifest","show":"/manifest/show/$%7Bid%7D","new":"/manifest/new","create":"/manifest/create","edit":"/manifest/edit/$%7Bid%7D","update":"/manifest/update/$%7Bid%7D","delete":"/manifest/delete/$%7Bid%7D","destroy":"/manifest/destroy/$%7Bid%7D","upload":"/manifest_item/upload","remit":"/manifest/remit/$%7Bid%7D"}}'),
          ManifestItem =    o$('{"Action":{"new":{"submit":{"label":"Submit","if_enabled":{"tooltip":"Proceed with this action"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do nothing and return to the previous screen"},"if_disabled":{"tooltip":"Not able to cancel at this point"}},"select":{"label":"Upload","if_enabled":{"tooltip":"Include data from an external file"},"if_disabled":{"tooltip":"Not able to choose a file right now"}}},"edit":{"submit":{"label":"Submit","if_enabled":{"tooltip":"Proceed with this action"},"if_disabled":{"tooltip":"Conditions have not yet been met to proceed"}},"cancel":{"label":"CANCEL","if_enabled":{"tooltip":"Do nothing and return to the previous screen"},"if_disabled":{"tooltip":"Not able to cancel at this point"}},"select":{"label":"Upload","if_enabled":{"tooltip":"Include data from an external file"},"if_disabled":{"tooltip":"Not able to choose a file right now"}}},"upload":{}},"Filter":{"available":{"label":"All fields","label_narrow":"All","tooltip":"Reveal all data fields"},"invalid":{"label":"Incomplete fields","label_narrow":"Incomplete","tooltip":"Show fields that require attention"},"filled":{"label":"Completed fields","label_narrow":"Completed","tooltip":"Show fields that have data"},"all":{"label":"All plus internal-use fields","label_narrow":"All++","tooltip":"Show all record fields including read-only fields","role":"administrator"}},"Status":{"required":{"label":"⚠","spoken":"warning icon","tooltip":"%{this} is a required field"},"invalid":{"label":"⚠","spoken":"warning icon","tooltip":"The provided value is invalid"},"valid":{"label":"✔","spoken":"checkmark icon","tooltip":"The provided value is valid"},"disabled":{"label":"✖","spoken":"X icon"},"blank":{"label":" "}},"Uploader":null,"Record":{"List":{"class":"manifest_item-list"},"FilterOptions":{"Control":{}},"GroupPanel":{"Control":{}},"ListFilter":{"Control":{}}},"Mime":{"to_fmt":{"application/epub+zip":["epub"],"application/epub-file":["epub"],"application/pdf":["pdf"],"application/vnd.pdf":["pdf"],"application/x-pdf":["pdf"],"text/pdf":["pdf"],"text/x-pdf":["pdf"],"application/msword":["word"],"application/vnd.ms-word":["word"],"application/vnd.openxmlformats-officedocument.wordprocessingml.document":["word"],"application/rtf":["rtf"],"text/rtf":["rtf"],"application/html":["html"],"application/xhtml+xml":["html"],"application/x-mimearchive":["html"],"message/rfc822":["html"],"multipart/related":["html"],"application/x-tex":["tex"],"application/x-latex":["latex"],"application/x-dtbook+xml":["daisy"],"application/x-daisy":["daisy","daisyAudio"],"application/x-dtbook-xml":["daisyAudio"],"application/x-brf":["brf"],"application/x-braille":["braille"],"application/kurzweil":["kurzweil"],"application/x-tactile":["tactile"]}},"Path":{"upload":"/manifest_item/upload"},"Label":{"file_status":{"missing":"No content has been provided","invalid":"The provided content is problematic","hidden":"The indicated content cannot be accessed","corrupt":"The indicated content is invalid or corrupt","bad_read":"A network problem prevented acquiring the content","name_only":"A content file name has been identified","url_only":"A content network location has been identified","complete":"Remediated content has been provided"},"data_status":{"missing":"No information has been provided","invalid":"One or more data field(s) are invalid","minimal":"Only minimal information has been provided","no_bib":"No bibliographic information has been provided","need_bib":"Required bibliographic information is still needed","min_bib":"Minimal bibliographic information has been provided; have you tried 🔍 Lookup?","no_rem":"No remediation information has been provided","need_rem":"Required remediation information is still needed","min_rem":"Minimal remediation information has been provided","complete":"Sufficient bibliographic and remediation information"},"ready_status":{"missing":"This record is not ready for submission","unsaved":"This record still needs to be saved to make it submittable","ready":"This record is ready for submission","db_fail":"Database failure prevented completion","store_fail":"File upload failure prevented completion","index_fail":"Indexing failure prevented completion","complete":"This record has been submitted"}},"Option":{"EMBED_UPLOADER":false}}');

    // ========================================================================
    // Vocabulary terms
    // ========================================================================

    /** @type {Object} */
    const Terms = {

        EMMA:                           'EMMA',

        all:                            'all',
        also:                           'also',
        entry:                          'entry',
        error:                          'error',
        file:                           'file',
        for:                            'for',
        from:                           'from',
        invalid:                        'invalid',
        item:                           'item',
        match:                          'match',
        not:                            'not',
        one:                            'one',
        original:                       'original',
        other:                          'other',
        problem:                        'problem',
        resolved:                       'resolved',
        result:                         'result',
        the:                            'the',

        field: {
            readonly:                   'This cannot be changed for an existing EMMA entry',
            validation: {
                empty:                  'empty value',
                no_server:              'Could not contact server for validation',
                too_big:                'Too many characters.',
                too_small:              'Not enough characters.',
            },
        },
        flash: {
            client: {
                no_fetch:               'could not fetch message',
                no_data:                'no data for message',
                bad_data:               'unexpected data type',
            },
        },
        form: {
            cancel_first:               'Cancel this submission before retrying',
            no_lookup:                  'Bibliographic metadata is inherited from the original repository entry.',
            success:                    'Changes saved',
            unchangeable:               'NOT CHANGEABLE WHILE THE SERVER IS OFFLINE',
            action: {
                create:                 'create',
                created:                'created',
                update:                 'update',
                updated:                'updated',
            },
        },
        lookup: {
            field_is:                   'field is',
            no_changes:                 'No fields changed',
            lock: {
                label:                  'keep',
                tooltip:                'Click to prevent this data field from being replaced',
            },
            unlock: {
                label:                  'change',
                tooltip:                'Click to allow this data field to be replaceable',
            },
            column: {
                selection:              'USE',
                tag:                    'FROM',
                dc_identifier:          'IDENTIFIER',
                dc_title:               'TITLE',
                dc_creator:             'AUTHOR/CREATOR',
                dc_publisher:           'PUBLISHER',
                emma_publicationDate:   'DATE',
                dcterms_dateCopyright:  'YEAR',
                dc_description:         'DESCRIPTION',
            },
        },
        md: {
            clipboard: {
                access:                 'Change settings to allow clipboard access',
                copied:                 '(copied)',
                failed:                 '(failed)',
                saved:                  'saved in the clipboard',
                unknown:                'unknown error',
                data: {
                    image:              'Image',
                    no_image:           'No image',
                    nothing:            'Nothing',
                },
                input: {
                    file_name:          '(clipboard)',
                },
            },
            copy: {
                tooltip:                'Copy this output to clipboard',
            },
            response: {
                error:                  'ERROR',
                fatal:                  'FATAL',
                unknown:                'unknown error',
                no_item:                'could not find item',
                size_limit:             'API only accepts images <= 5 megabytes',
                bad_http:               'unexpected HTTP',
                no_data:                'No image data supplied',
                no_req:                 'Missing request identifier to check',
            },
            status: {
                starting:               'STARTING',
                failed:                 'FAILED',
                fetching:               'FETCHING',
                submitting:             'SUBMITTING',
                initializing:           'INITIALIZING',
                timeout:                'TIMEOUT',
            },
        },
        search_analysis: {
            early_exile:                'A LATER PAGE OF SEARCH RESULTS HAS ITEM(S) MATCHING THIS ONE',
            error:                      'THIS ITEM IS OUT-OF-SEQUENCE',
            fields:                     'specific metadata field(s)',
            jump:                       'Jump to the first occurrence on the page of this identity',
            late_exile:                 'THIS ITEM BELONGS ON AN EARLIER PAGE OF SEARCH RESULTS',
            tooltip:                    'Relevancy based on',
        },
        search_bar: {
            button: {
                label:                  'Search',
            },
        },
        search_filters: {
            remove_all:                 'Remove all selected values',
        },
        status: {
            offline:                    'EMMA is offline',
        },
        submission: {
            blocked:                    'Files must be resolved before the submission process can begin',
            completed:                  'This item has already been submitted.',
            conn_error:                 'Connection error',
            none_saved:                 'None of the items in the manifest have been completed and saved',
            not_selectable:             'not selectable until resolved',
            ready_for_upload:           'ready for upload',
            refresh:                    'Refresh this page to re-authenticate.',
            still_needed:               'still needed',
            submitted_as:               'submitted as entry',
            failed: {
                cancel:                 'Cancel failed',
                pause:                  'Pause failed',
                resume:                 'Resume failed',
                submit:                 'Submission failed',
            },
            status: {
                complete:               'Completed',
                done:                   'Worker done',
                starting:               'Working',
                step:                   'Submission step',
                unexpected:             'unexpected',
            },
        },
        table: {
            sort: {
                ascending:              'Sorted; click to reverse-sort on this column',
                descending:             'Reverse-sorted; click to stop sorting on this column',
                none:                   'Unsorted; click to sort on this column',
            },
        },
        uploader: {
            error:                      'FILE UPLOAD ERROR',
            paused:                     'paused',
            placeholder:                'Uploading...',
            results:                    'Upload results',
            resumed:                    'resumed',
            state: {
                canceled:               'Uploading CANCELED',
                paused:                 'Uploading PAUSED',
                resumed:                'Uploading RESUMED',
                retrying:               'Retrying',
                uploading:              'Uploading',
            },
        },
    };

    // ========================================================================
    // Application settings
    // ========================================================================

    const settings = {
        APP_DEBUG,
        RAILS_ENV,
        DEPLOYED,
        SESSION_ID,
        SEARCH_ANALYSIS,
        Debug,
        Repo,
        Analytics,
        Field,
        Image,
        Panel,
        Tree,
        Grid,
        Popup,
        Scroll,
        Search,
        Download,
        Lookup,
        Org,
        User,
        Account,
        Enrollment,
        Upload,
        Downloads,
        Manifest,
        ManifestItem,
        Terms,
    };

    // Update with any configuration values injected from the server.
    const tag = "OverrideScriptSettings";
    for (const [key, value] of Object.entries(setting_overrides)) {
        const current = settings[key];
        const type    = typeof value;
        if (type === "undefined") {
            console.log(`${tag}: ${key}: skipping "${type}" value`);
        } else if (type === "function") {
            console.warn(`${tag}: ${key}: invalid "${type}" value`);
        } else if (Array.isArray(current) || (typeof current !== "object")) {
            settings[key] = value;
        } else if (type === "object") {
            settings[key] = { ...settings[key], ...value };
        } else {
            console.warn(`${tag}: ${key}: cannot merge "${type}" value`);
        }
    }

    // ========================================================================
    // Exposed values
    // ========================================================================

    return deepFreeze(settings);

})();
