*** Settings ***
Documentation       API keys give servers a credential that acts as the user who made it.
Resource            ../../../resources/identityx/steps.resource


*** Test Cases ***
An API key authenticates as the user who made it
    Given a signed-in user who owns a project
    When they create an API key for the project
    Then the raw API key is handed over
    And the API key authenticates as them
    And the API key can list the project's actors

Creating an API key reveals nothing but the raw key
    Given a signed-in user who owns a project
    When they create an API key for the project
    Then the raw API key is handed over
    And only the raw key and public details are returned

An expired API key is refused
    Given a signed-in user who owns a project
    When they create an API key that already expired
    Then the raw API key is handed over
    And the API key is refused

A made-up API key is refused
    When someone authenticates with a made-up API key
    Then the request is unauthorized

Project users cannot create API keys
    Given a signed-in user who owns a project
    And a user signed in to that project
    When they create an API key for the project
    Then the request is unauthorized
